package compose

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/rewdy/docker-dude/internal/runner"
)

// StepKind is what a plan step does.
type StepKind int

const (
	StepPull    StepKind = iota // fetch a pulled service's image
	StepBuild                   // rebuild a built service, re-fetching its base image
	StepUp                      // recreate a container on the current image
	StepPrune                   // clear the build cache
	StepDown                    // remove containers (and optionally volumes)
	StepRmImage                 // remove one image
)

func (k StepKind) String() string {
	return [...]string{"pull", "build", "recreate", "clear build cache", "remove", "remove image"}[k]
}

// Step is one command in a plan.
type Step struct {
	Kind    StepKind
	Service string   // empty for stack-wide steps
	Args    []string // argv after "docker"
	Note    string   // one line of plain English shown beside the command
}

// Parts returns the command as shell-quoted words, so wrapping never splits a
// quoted path.
func (s Step) Parts() []string {
	return runner.Result{Args: append([]string{"docker"}, s.Args...)}.QuotedArgs()
}

// CommandLine is the step as a copy-pasteable shell line.
func (s Step) CommandLine() string { return strings.Join(s.Parts(), " ") }

// Label is short text for the progress line, e.g. "pulling web".
func (s Step) Label() string {
	verb := [...]string{"pulling", "building", "recreating", "clearing the build cache", "removing", "removing image"}[s.Kind]
	if s.Service == "" {
		return verb
	}
	return verb + " " + s.Service
}

// Plan is an ordered list of steps with the options that shaped it.
type Plan struct {
	Stack   Stack
	Steps   []Step
	NoCache bool
	// Skipped names services left out, and why, so the preview can say so.
	Skipped map[string]string
}

// HasBuild reports whether any step is a build, which is when --no-cache applies.
func (p Plan) HasBuild() bool {
	return slices.ContainsFunc(p.Steps, func(s Step) bool { return s.Kind == StepBuild })
}

// Empty reports whether there is nothing to run.
func (p Plan) Empty() bool { return len(p.Steps) == 0 }

// Commands returns every step's command line, in order.
func (p Plan) Commands() []string {
	out := make([]string, len(p.Steps))
	for i, s := range p.Steps {
		out[i] = s.CommandLine()
	}
	return out
}

// Running reports whether a service has a container that is up or paused.
// Only those are recreated: starting a service the user stopped on purpose
// would be a surprise.
func Running(img ServiceImage) bool {
	return img.State == "running" || img.State == "paused" || img.State == "restarting"
}

// Reasons a service is left out of a plan.
const (
	SkipOneOff  = "one-off container"
	SkipNoImage = "no image reference"
)

// MakeFresh builds the plan that brings the named services up to date: pull
// (or build with --pull, optionally --no-cache) and then recreate with
// `up -d --no-deps` so dependencies are not bounced. Services with no running
// container are fetched but not started. With no names, every service is used.
//
// Pulls are issued together, builds one per service, and recreates last, so a
// failed pull never leaves a half-recreated stack.
func MakeFresh(s Stack, images []ServiceImage, services []string, noCache bool) Plan {
	p := Plan{Stack: s, NoCache: noCache, Skipped: map[string]string{}}

	want := map[string]bool{}
	for _, n := range services {
		want[n] = true
	}
	var pulls, builds, ups []Step
	for _, img := range images {
		if len(want) > 0 && !want[img.Service] {
			continue
		}
		switch {
		case img.OneOff:
			p.Skipped[img.Service] = SkipOneOff
			continue
		case !ValidRef(img.Ref):
			p.Skipped[img.Service] = SkipNoImage
			continue
		}
		if img.Built {
			args := []string{"--pull"}
			note := "rebuild, re-fetching the base image"
			if noCache {
				args = append(args, "--no-cache")
				note = "rebuild every layer, re-fetching the base image"
			}
			builds = append(builds, Step{StepBuild, img.Service, s.Args("build", append(args, img.Service)...), note})
		} else {
			pulls = append(pulls, Step{StepPull, img.Service, s.Args("pull", img.Service), "fetch the current image"})
		}
		if Running(img) {
			ups = append(ups, Step{StepUp, img.Service, s.Args("up", "-d", "--no-deps", img.Service), "recreate the container on the new image"})
		} else {
			p.Skipped[img.Service] = "not running: image fetched, container left stopped"
		}
	}
	p.Steps = append(append(append(p.Steps, pulls...), builds...), ups...)
	return p
}

// WithNoCache returns the plan rebuilt with the no-cache option set. Only the
// build commands change.
func (p Plan) WithNoCache(on bool, images []ServiceImage) Plan {
	var names []string
	for _, st := range p.Steps {
		if st.Service != "" && !slices.Contains(names, st.Service) {
			names = append(names, st.Service)
		}
	}
	for svc, why := range p.Skipped {
		if strings.HasPrefix(why, "not running") && !slices.Contains(names, svc) {
			names = append(names, svc)
		}
	}
	return MakeFresh(p.Stack, images, names, on)
}

// StepResult is the outcome of one executed step.
type StepResult struct {
	Step   Step
	Result runner.Result
}

// Outcome describes how far a plan got.
type Outcome struct {
	Done   []StepResult // steps that ran and succeeded
	Failed *StepResult  // the step that failed, if any
	Unrun  []Step       // steps never started
}

// OK reports whether every step ran and succeeded.
func (o Outcome) OK() bool { return o.Failed == nil && len(o.Unrun) == 0 }

// Summary is one plain sentence about what happened.
func (o Outcome) Summary() string {
	switch {
	case o.OK():
		return fmt.Sprintf("Done: %d step(s) completed.", len(o.Done))
	case o.Failed != nil:
		return fmt.Sprintf("Stopped at %q after %d step(s). %d step(s) were not run.",
			o.Failed.Step.Label(), len(o.Done), len(o.Unrun))
	}
	return "Cancelled."
}

// PlanTimeout bounds one pull or build; they can legitimately take many minutes.
const PlanTimeout = 30 * time.Minute

// RunStep runs one step under PlanTimeout. The UI runs steps one at a time so it
// can show progress and stay responsive; RunPlan runs them back to back.
func RunStep(ctx context.Context, ex runner.Executor, st Step) runner.Result {
	sctx, cancel := context.WithTimeout(ctx, PlanTimeout)
	defer cancel()
	return ex.Run(sctx, st.Args...)
}

// Progress is told which step is about to run (1-based) before it starts.
type Progress func(n, total int, s Step)

// RunPlan runs the steps in order, each under PlanTimeout, and stops at the
// first failure so a failed pull is never followed by a recreate. A cancelled
// context also stops it, leaving the remaining steps unrun.
func RunPlan(ctx context.Context, ex runner.Executor, p Plan, progress Progress) Outcome {
	var out Outcome
	for i, st := range p.Steps {
		if ctx.Err() != nil {
			out.Unrun = append(out.Unrun, p.Steps[i:]...)
			return out
		}
		if progress != nil {
			progress(i+1, len(p.Steps), st)
		}
		res := RunStep(ctx, ex, st)
		if !res.OK() {
			out.Failed = &StepResult{Step: st, Result: res}
			out.Unrun = append(out.Unrun, p.Steps[i+1:]...)
			return out
		}
		out.Done = append(out.Done, StepResult{Step: st, Result: res})
	}
	return out
}
