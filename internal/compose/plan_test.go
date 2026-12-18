package compose

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rewdy/docker-dude/internal/runner"
)

func planStack() Stack {
	return Stack{Name: "p", ConfigFiles: []string{"/w/c.yml"}, ProjectDir: "/w"}
}

func planImages() []ServiceImage {
	return []ServiceImage{
		{Service: "api", Ref: "p-api", Built: true, State: "running"},
		{Service: "cache", Ref: "valkey:8", State: "running"},
		{Service: "job", Ref: "busybox:1", State: "exited"},
		{Service: "web", Ref: "nginx:alpine", State: "paused"},
	}
}

var base = []string{"compose", "-p", "p", "-f", "/w/c.yml", "--project-directory", "/w"}

func argv(tail ...string) []string { return append(append([]string{}, base...), tail...) }

func TestMakeFreshPulledService(t *testing.T) {
	p := MakeFresh(planStack(), planImages(), []string{"cache"}, false)
	want := [][]string{argv("pull", "cache"), argv("up", "-d", "--no-deps", "cache")}
	if got := stepArgs(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	if p.HasBuild() {
		t.Fatal("no build in a pull plan")
	}
}

func TestMakeFreshBuiltServiceBuildsWithPull(t *testing.T) {
	p := MakeFresh(planStack(), planImages(), []string{"api"}, false)
	want := [][]string{argv("build", "--pull", "api"), argv("up", "-d", "--no-deps", "api")}
	if got := stepArgs(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	if !p.HasBuild() {
		t.Fatal("HasBuild")
	}
}

func TestMakeFreshNoCache(t *testing.T) {
	p := MakeFresh(planStack(), planImages(), []string{"api"}, true)
	if got := stepArgs(p)[0]; !reflect.DeepEqual(got, argv("build", "--pull", "--no-cache", "api")) {
		t.Fatalf("got %v", got)
	}
	// --no-cache never leaks into a pull.
	p = MakeFresh(planStack(), planImages(), []string{"cache"}, true)
	for _, a := range stepArgs(p) {
		if slices_contains(a, "--no-cache") {
			t.Fatalf("pull plan carries --no-cache: %v", a)
		}
	}
}

func slices_contains(a []string, s string) bool {
	for _, x := range a {
		if x == s {
			return true
		}
	}
	return false
}

func stepArgs(p Plan) [][]string {
	var out [][]string
	for _, s := range p.Steps {
		out = append(out, s.Args)
	}
	return out
}

func TestMakeFreshWholeStackOrdersPullsBuildsThenRecreates(t *testing.T) {
	p := MakeFresh(planStack(), planImages(), nil, false)
	var kinds []StepKind
	for _, s := range p.Steps {
		kinds = append(kinds, s.Kind)
	}
	want := []StepKind{StepPull, StepPull, StepBuild, StepUp, StepUp, StepUp} // cache,job,web pulled; api built
	// pulls: cache, job, web (job fetched but not started); builds: api; recreates: api, cache, web
	want = []StepKind{StepPull, StepPull, StepPull, StepBuild, StepUp, StepUp, StepUp}
	if !reflect.DeepEqual(kinds, want) {
		t.Fatalf("kinds %v want %v", kinds, want)
	}
	// A failed pull must come before any recreate, so it can never half-update the stack.
	firstUp := -1
	for i, k := range kinds {
		if k == StepUp {
			firstUp = i
			break
		}
	}
	for i := firstUp; i < len(kinds); i++ {
		if kinds[i] != StepUp {
			t.Fatalf("a fetch step follows a recreate: %v", kinds)
		}
	}
}

func TestMakeFreshOnlyRecreatesRunningOrPausedServices(t *testing.T) {
	p := MakeFresh(planStack(), planImages(), nil, false)
	ups := map[string]bool{}
	for _, s := range p.Steps {
		if s.Kind == StepUp {
			ups[s.Service] = true
		}
	}
	if ups["job"] {
		t.Fatal("a stopped service must not be started")
	}
	if !ups["web"] || !ups["cache"] || !ups["api"] {
		t.Fatalf("running and paused services are recreated: %v", ups)
	}
	if !strings.Contains(p.Skipped["job"], "left stopped") {
		t.Fatalf("the preview must say so: %q", p.Skipped["job"])
	}
	// But its image is still fetched.
	var pulled bool
	for _, s := range p.Steps {
		pulled = pulled || (s.Kind == StepPull && s.Service == "job")
	}
	if !pulled {
		t.Fatal("the stopped service's image should still be fetched")
	}
}

func TestMakeFreshNeverUsesNoDepsOnPullOrBuild(t *testing.T) {
	for _, s := range MakeFresh(planStack(), planImages(), nil, false).Steps {
		if s.Kind != StepUp && slices_contains(s.Args, "--no-deps") {
			t.Fatalf("--no-deps belongs to recreate only: %v", s.Args)
		}
		if s.Kind == StepUp && !slices_contains(s.Args, "--no-deps") {
			t.Fatalf("recreate must not bounce dependencies: %v", s.Args)
		}
	}
}

func TestMakeFreshSkipsUnusableServices(t *testing.T) {
	imgs := append(planImages(),
		ServiceImage{Service: "blank", Ref: "/nginx:alpine", State: "running"},
		ServiceImage{Service: "adhoc", Ref: "x:1", State: "running", OneOff: true})
	p := MakeFresh(planStack(), imgs, nil, false)
	if p.Skipped["blank"] != SkipNoImage || p.Skipped["adhoc"] != SkipOneOff {
		t.Fatalf("skipped: %v", p.Skipped)
	}
	for _, c := range p.Commands() {
		if strings.Contains(c, "blank") || strings.Contains(c, "adhoc") || strings.Contains(c, " /nginx") {
			t.Fatalf("an unusable service leaked into the plan: %s", c)
		}
	}
}

func TestMakeFreshUnknownServiceIsNotInvented(t *testing.T) {
	if p := MakeFresh(planStack(), planImages(), []string{"nope"}, false); !p.Empty() {
		t.Fatalf("got %v", p.Commands())
	}
}

func TestPlanCommandsAreCopyPasteable(t *testing.T) {
	s := Stack{Name: "my stack", ConfigFiles: []string{"/a b/c.yml"}}
	p := MakeFresh(s, []ServiceImage{{Service: "web", Ref: "nginx", State: "running"}}, nil, false)
	got := p.Commands()[0]
	want := "docker compose -p 'my stack' -f '/a b/c.yml' --project-directory '/a b' pull web"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestWithNoCacheChangesOnlyBuilds(t *testing.T) {
	imgs := planImages()
	p := MakeFresh(planStack(), imgs, nil, false)
	q := p.WithNoCache(true, imgs)
	if !q.NoCache {
		t.Fatal("flag not set")
	}
	if len(q.Steps) != len(p.Steps) {
		t.Fatalf("same steps expected: %d vs %d", len(q.Steps), len(p.Steps))
	}
	for i := range p.Steps {
		hadNC := slices_contains(q.Steps[i].Args, "--no-cache")
		if hadNC != (p.Steps[i].Kind == StepBuild) {
			t.Errorf("step %d (%s): no-cache=%v", i, p.Steps[i].Kind, hadNC)
		}
	}
	if r := q.WithNoCache(false, imgs); slices_contains(strings.Fields(strings.Join(r.Commands(), " ")), "--no-cache") {
		t.Fatal("toggling back off must remove it")
	}
}

// ---- 4.2 runner -----------------------------------------------------------

type scripted struct {
	calls   [][]string
	results map[string]runner.Result
	ctxs    []context.Context
}

func (s *scripted) Run(ctx context.Context, args ...string) runner.Result {
	s.calls = append(s.calls, args)
	s.ctxs = append(s.ctxs, ctx)
	if r, ok := s.results[strings.Join(args, " ")]; ok {
		r.Args = append([]string{"docker"}, args...)
		return r
	}
	return runner.Result{Args: append([]string{"docker"}, args...)}
}

func TestRunPlanRunsEveryStepInOrder(t *testing.T) {
	p := MakeFresh(planStack(), planImages(), []string{"cache", "api"}, false)
	ex := &scripted{}
	var seen []string
	out := RunPlan(context.Background(), ex, p, func(n, total int, s Step) {
		seen = append(seen, s.Label())
		if total != len(p.Steps) || n < 1 || n > total {
			t.Errorf("progress %d/%d", n, total)
		}
	})
	if !out.OK() || len(out.Done) != len(p.Steps) {
		t.Fatalf("outcome: %+v", out)
	}
	if !reflect.DeepEqual(ex.calls, stepArgs(p)) {
		t.Fatalf("calls differ from the plan:\n%v\n%v", ex.calls, stepArgs(p))
	}
	if strings.Join(seen, ",") != "pulling cache,building api,recreating api,recreating cache" {
		t.Fatalf("progress labels: %v", seen)
	}
}

func TestRunPlanPullFailureNeverRecreates(t *testing.T) {
	p := MakeFresh(planStack(), planImages(), []string{"cache", "web"}, false)
	fail := strings.Join(argv("pull", "cache"), " ")
	ex := &scripted{results: map[string]runner.Result{fail: {ExitCode: 1, Err: errString("x"), Stderr: "pull access denied"}}}

	out := RunPlan(context.Background(), ex, p, nil)

	if out.OK() || out.Failed == nil || out.Failed.Step.Service != "cache" || out.Failed.Step.Kind != StepPull {
		t.Fatalf("outcome: %+v", out)
	}
	for _, c := range ex.calls {
		if slices_contains(c, "up") {
			t.Fatalf("a recreate ran after a failed pull: %v", c)
		}
	}
	if len(out.Done) != 0 {
		t.Fatalf("nothing completed before the failure: %v", out.Done)
	}
	if len(out.Unrun) != len(p.Steps)-1 {
		t.Fatalf("unrun: %d of %d", len(out.Unrun), len(p.Steps))
	}
	if !strings.Contains(out.Summary(), `Stopped at "pulling cache"`) || !strings.Contains(out.Summary(), "not run") {
		t.Fatalf("summary: %s", out.Summary())
	}
	if out.Failed.Result.Stderr != "pull access denied" {
		t.Fatal("raw output must be kept for display")
	}
}

func TestRunPlanBuildFailureStops(t *testing.T) {
	p := MakeFresh(planStack(), planImages(), []string{"api"}, false)
	fail := strings.Join(argv("build", "--pull", "api"), " ")
	ex := &scripted{results: map[string]runner.Result{fail: {ExitCode: 1, Err: errString("x"), Stderr: "build failed"}}}
	out := RunPlan(context.Background(), ex, p, nil)
	if out.Failed == nil || out.Failed.Step.Kind != StepBuild || len(ex.calls) != 1 {
		t.Fatalf("outcome %+v calls %v", out, ex.calls)
	}
}

func TestRunPlanLaterFailureKeepsEarlierSteps(t *testing.T) {
	p := MakeFresh(planStack(), planImages(), []string{"cache", "web"}, false)
	fail := strings.Join(argv("up", "-d", "--no-deps", "web"), " ")
	ex := &scripted{results: map[string]runner.Result{fail: {ExitCode: 1, Err: errString("x")}}}
	out := RunPlan(context.Background(), ex, p, nil)
	if out.Failed == nil || out.Failed.Step.Service != "web" || len(out.Done) != 3 {
		t.Fatalf("outcome: done=%d failed=%+v", len(out.Done), out.Failed)
	}
}

func TestRunPlanEachStepGetsTheLongTimeout(t *testing.T) {
	p := MakeFresh(planStack(), planImages(), []string{"cache"}, false)
	ex := &scripted{}
	start := time.Now()
	RunPlan(context.Background(), ex, p, nil)
	for i, c := range ex.ctxs {
		dl, ok := c.Deadline()
		if !ok {
			t.Fatalf("step %d has no deadline", i)
		}
		left := dl.Sub(start)
		if left < 29*time.Minute || left > 31*time.Minute {
			t.Errorf("step %d deadline is %v out, want about 30m", i, left)
		}
	}
	if PlanTimeout < 20*time.Minute {
		t.Fatal("pulls and builds need minutes, not the 15s used for reads")
	}
}

func TestRunPlanCancelledContextRunsNothing(t *testing.T) {
	p := MakeFresh(planStack(), planImages(), []string{"cache"}, false)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ex := &scripted{}
	out := RunPlan(ctx, ex, p, nil)
	if len(ex.calls) != 0 || len(out.Unrun) != len(p.Steps) || out.OK() {
		t.Fatalf("calls=%v out=%+v", ex.calls, out)
	}
	if out.Summary() != "Cancelled." {
		t.Fatalf("summary: %s", out.Summary())
	}
}

func TestRunPlanTimeoutOnOneStepIsAFailure(t *testing.T) {
	p := MakeFresh(planStack(), planImages(), []string{"cache"}, false)
	ex := &scripted{results: map[string]runner.Result{
		strings.Join(argv("pull", "cache"), " "): {ExitCode: -1, Err: context.DeadlineExceeded},
	}}
	out := RunPlan(context.Background(), ex, p, nil)
	if out.Failed == nil || len(ex.calls) != 1 {
		t.Fatalf("a timed-out pull must stop the plan: %+v", out)
	}
}

func TestEmptyPlanRunsNothing(t *testing.T) {
	out := RunPlan(context.Background(), &scripted{}, Plan{}, nil)
	if !out.OK() || out.Summary() != "Done: 0 step(s) completed." {
		t.Fatalf("%+v %s", out, out.Summary())
	}
}

func TestStepKindAndLabelWording(t *testing.T) {
	for k := StepPull; k <= StepDown; k++ {
		if k.String() == "" || (Step{Kind: k, Service: "x"}).Label() == "" {
			t.Errorf("kind %d lacks wording", k)
		}
	}
	if (Step{Kind: StepPrune}).Label() != "clearing the build cache" {
		t.Fatal("stack-wide labels carry no service")
	}
}
