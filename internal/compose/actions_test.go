package compose

import (
	"context"
	"reflect"
	"testing"

	"github.com/rewdy/docker-dude/internal/runner"
)

func TestActionArgv(t *testing.T) {
	cases := []struct {
		name string
		run  func(ex runner.Executor)
		want []string
	}{
		{"restart stack", func(ex runner.Executor) { Restart(context.Background(), ex, Target{Stack: "p"}) },
			[]string{"compose", "-p", "p", "restart"}},
		{"restart service", func(ex runner.Executor) { Restart(context.Background(), ex, Target{Stack: "p", Service: "web"}) },
			[]string{"compose", "-p", "p", "restart", "web"}},
		{"pause service", func(ex runner.Executor) { Pause(context.Background(), ex, Target{Stack: "p", Service: "web"}) },
			[]string{"compose", "-p", "p", "pause", "web"}},
		{"unpause stack", func(ex runner.Executor) { Unpause(context.Background(), ex, Target{Stack: "p"}) },
			[]string{"compose", "-p", "p", "unpause"}},
		{"down", func(ex runner.Executor) { Down(context.Background(), ex, "p", false) },
			[]string{"compose", "-p", "p", "down"}},
		{"down volumes", func(ex runner.Executor) { Down(context.Background(), ex, "p", true) },
			[]string{"compose", "-p", "p", "down", "-v"}},
		{"down preview", func(ex runner.Executor) { DownPreview(context.Background(), ex, "p", false) },
			[]string{"compose", "-p", "p", "down", "--dry-run"}},
		{"down volumes preview", func(ex runner.Executor) { DownPreview(context.Background(), ex, "p", true) },
			[]string{"compose", "-p", "p", "down", "-v", "--dry-run"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &runner.Fake{}
			c.run(f)
			if len(f.Calls) != 1 || !reflect.DeepEqual(f.Calls[0], c.want) {
				t.Fatalf("calls=%v want %v", f.Calls, c.want)
			}
		})
	}
}

func TestShellArgs(t *testing.T) {
	got := ShellArgs(Target{Stack: "p", Service: "web"})
	want := []string{"compose", "-p", "p", "exec", "web", "sh", "-c", "command -v bash >/dev/null 2>&1 && exec bash || exec sh"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	cmd := ShellCommand(Target{Stack: "p", Service: "web"})
	if cmd.Args[0] != "docker" || cmd.Args[1] != "compose" {
		t.Fatalf("cmd args: %v", cmd.Args)
	}
}

func TestParsePreviewReal(t *testing.T) {
	p := ParsePreview(string(fixture(t, "down_dryrun.txt")))

	wantRemove := []Item{
		{"Container", "vylor-chat-api-redis-1"},
		{"Container", "vylor-chat-api-nginx-1"},
		{"Container", "vylor-chat-api-swagger-ui-1"},
	}
	if !reflect.DeepEqual(p.Remove, wantRemove) {
		t.Fatalf("remove=%v", p.Remove)
	}
	// Shared network is reported in-use: kept, not removed, with a reason.
	net := Item{"Network", "commercial-chat-api"}
	if len(p.Kept) != 1 || p.Kept[0] != net {
		t.Fatalf("kept=%v", p.Kept)
	}
	if p.Reasons[net] == "" {
		t.Fatal("kept item needs a reason")
	}
	if !p.VolumesKept() {
		t.Fatal("volumes are kept without -v")
	}
}

func TestParsePreviewVolumes(t *testing.T) {
	p := ParsePreview(" Volume data Removing\n Volume data Removed\n")
	if len(p.Remove) != 1 || p.Remove[0] != (Item{"Volume", "data"}) {
		t.Fatalf("remove=%v", p.Remove)
	}
}

func TestParsePreviewIgnoresNoiseAndEmpty(t *testing.T) {
	p := ParsePreview("\nwarning: something\n Image foo Removing\n")
	if len(p.Remove) != 0 || len(p.Kept) != 0 {
		t.Fatalf("got %+v", p)
	}
}

func TestDownPreviewSetsWithVolumes(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{
		"compose -p p down -v --dry-run": {Stdout: " Volume data Removed\n"},
	}}
	p, res := DownPreview(context.Background(), f, "p", true)
	if !res.OK() || p.VolumesKept() || len(p.Remove) != 1 {
		t.Fatalf("p=%+v res=%+v", p, res)
	}
}

func TestShellCheckArgv(t *testing.T) {
	f := &runner.Fake{}
	ShellCheck(context.Background(), f, Target{Stack: "p", Service: "web"})
	want := []string{"compose", "-p", "p", "exec", "-T", "web", "sh", "-c", "command -v bash >/dev/null 2>&1 || command -v sh >/dev/null 2>&1"}
	if len(f.Calls) != 1 || !reflect.DeepEqual(f.Calls[0], want) {
		t.Fatalf("calls=%v", f.Calls)
	}
}
