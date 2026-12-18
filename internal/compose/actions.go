package compose

import (
	"context"
	"os/exec"
	"strings"

	"github.com/rewdy/docker-dude/internal/runner"
)

// Target selects what an action applies to. An empty Service means the whole stack.
type Target struct {
	Stack   string
	Service string
}

func (t Target) args(verb string, extra ...string) []string {
	a := []string{"compose", "-p", t.Stack, verb}
	a = append(a, extra...)
	if t.Service != "" {
		a = append(a, t.Service)
	}
	return a
}

// Restart restarts the stack or one service.
func Restart(ctx context.Context, ex runner.Executor, t Target) runner.Result {
	return ex.Run(ctx, t.args("restart")...)
}

// Pause pauses the stack or one service.
func Pause(ctx context.Context, ex runner.Executor, t Target) runner.Result {
	return ex.Run(ctx, t.args("pause")...)
}

// Unpause resumes the stack or one service.
func Unpause(ctx context.Context, ex runner.Executor, t Target) runner.Result {
	return ex.Run(ctx, t.args("unpause")...)
}

// Down removes the stack's containers and networks. Volumes are kept unless
// withVolumes is true, which also deletes them.
func Down(ctx context.Context, ex runner.Executor, stack string, withVolumes bool) runner.Result {
	return ex.Run(ctx, downArgs(stack, withVolumes, false)...)
}

// DownPreview runs `down --dry-run` and reports what would be removed.
func DownPreview(ctx context.Context, ex runner.Executor, stack string, withVolumes bool) (Preview, runner.Result) {
	res := ex.Run(ctx, downArgs(stack, withVolumes, true)...)
	p := ParsePreview(res.Stdout + "\n" + res.Stderr)
	p.WithVolumes = withVolumes
	return p, res
}

func downArgs(stack string, withVolumes, dryRun bool) []string {
	a := []string{"compose", "-p", stack, "down"}
	if withVolumes {
		a = append(a, "-v")
	}
	if dryRun {
		a = append(a, "--dry-run")
	}
	return a
}

// ShellCommand returns an interactive shell for a service, to be handed the
// terminal. It prefers bash and falls back to sh.
func ShellCommand(t Target) *exec.Cmd {
	return exec.Command("docker", ShellArgs(t)...)
}

// ShellArgs is the argv (without the binary) behind ShellCommand.
func ShellArgs(t Target) []string {
	return []string{
		"compose", "-p", t.Stack, "exec", t.Service,
		"sh", "-c", "command -v bash >/dev/null 2>&1 && exec bash || exec sh",
	}
}

// Item is one resource touched by an action.
type Item struct {
	Kind string // Container, Network, Volume
	Name string
}

// Preview describes what a `down` would do, parsed from `--dry-run` output.
type Preview struct {
	Remove      []Item
	Kept        []Item // resources compose would leave, with Reason
	Reasons     map[Item]string
	WithVolumes bool
}

// VolumesKept reports whether the preview leaves volumes (and their data) alone.
func (p Preview) VolumesKept() bool { return !p.WithVolumes }

// ParsePreview parses lines like " Container web-1 Removed" or
// " Network n Resource is still in use". Unrecognised lines are ignored.
func ParsePreview(out string) Preview {
	p := Preview{Reasons: map[Item]string{}}
	seen := map[Item]bool{}
	kept := map[Item]bool{}
	var order []Item

	for line := range strings.SplitSeq(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		switch f[0] {
		case "Container", "Network", "Volume":
		default:
			continue
		}
		it := Item{Kind: f[0], Name: f[1]}
		verb := strings.Join(f[2:], " ")
		switch verb {
		case "Removing", "Removed":
			if !seen[it] {
				seen[it] = true
				order = append(order, it)
			}
		default:
			if strings.HasPrefix(verb, "Resource is still in use") {
				kept[it] = true
				p.Reasons[it] = "still in use by something outside this stack"
			}
		}
	}
	for _, it := range order {
		if kept[it] {
			p.Kept = append(p.Kept, it)
		} else {
			p.Remove = append(p.Remove, it)
		}
	}
	return p
}

// ShellCheck verifies the container has bash or sh before the terminal is
// handed over, so "no shell" is reported cleanly instead of being guessed from
// an exit code (a shell exits 127 whenever its last command was not found).
func ShellCheck(ctx context.Context, ex runner.Executor, t Target) runner.Result {
	return ex.Run(ctx, "compose", "-p", t.Stack, "exec", "-T", t.Service,
		"sh", "-c", "command -v bash >/dev/null 2>&1 || command -v sh >/dev/null 2>&1")
}
