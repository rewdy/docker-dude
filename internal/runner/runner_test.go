package runner

import (
	"context"
	"testing"
)

func TestCommandLineQuoting(t *testing.T) {
	r := Result{Args: []string{"docker", "compose", "-p", "my stack", "exec", "-e", "A=it's"}}
	want := `docker compose -p 'my stack' exec -e 'A=it'\''s'`
	if got := r.CommandLine(); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFakeRecordsAndReturns(t *testing.T) {
	f := &Fake{Results: map[string]Result{"compose ls": {Stdout: "[]"}}}
	r := f.Run(context.Background(), "compose", "ls")
	if !r.OK() || r.Stdout != "[]" {
		t.Fatalf("unexpected result %+v", r)
	}
	if r.CommandLine() != "docker compose ls" {
		t.Fatalf("got %q", r.CommandLine())
	}
	if len(f.Calls) != 1 {
		t.Fatalf("calls=%v", f.Calls)
	}
}

func TestFakeUnknownCommandFails(t *testing.T) {
	r := (&Fake{}).Run(context.Background(), "nope")
	if r.OK() {
		t.Fatal("expected failure for unknown command")
	}
}

func TestDockerCapturesExitAndOutput(t *testing.T) {
	d := Docker{Bin: "sh"}
	r := d.Run(context.Background(), "-c", "echo out; echo err >&2; exit 3")
	if r.ExitCode != 3 || r.OK() {
		t.Fatalf("exit=%d ok=%v", r.ExitCode, r.OK())
	}
	if r.Stdout != "out\n" || r.Stderr != "err\n" {
		t.Fatalf("stdout=%q stderr=%q", r.Stdout, r.Stderr)
	}
	if r.Duration <= 0 {
		t.Fatal("duration not recorded")
	}
}

func TestDockerMissingBinary(t *testing.T) {
	r := Docker{Bin: "definitely-not-a-real-binary"}.Run(context.Background(), "x")
	if r.OK() || r.ExitCode != -1 || r.Err == nil {
		t.Fatalf("expected start failure, got %+v", r)
	}
}
