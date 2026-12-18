package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/rewdy/docker-dude/internal/runner"
)

func vol(name string, bytes int64, known bool, links int) Volume {
	return Volume{Name: name, Size: Size{Bytes: bytes, Known: known}, Links: links, UsageKnown: true}
}

// listFake answers the usage re-read with the given volumes.
func listFake(vols ...Volume) *runner.Fake {
	var b strings.Builder
	b.WriteString(`{"Volumes":[`)
	for i, v := range vols {
		if i > 0 {
			b.WriteString(",")
		}
		size := "0B"
		if v.Size.Known && v.Size.Bytes > 0 {
			size = v.Size.Human()
		}
		b.WriteString(`{"Name":"` + v.Name + `","Size":"` + size + `","Links":"` + string(rune('0'+v.Links)) + `","Labels":""}`)
	}
	b.WriteString(`]}`)
	return &runner.Fake{Results: map[string]runner.Result{"system df -v --format json": {Stdout: b.String()}}}
}

func rmKey(name string) string { return "volume rm " + name }

func TestRemoveArgsNeverUsePrune(t *testing.T) {
	if got := strings.Join(RemoveArgs("data"), " "); got != "volume rm data" {
		t.Fatalf("got %q", got)
	}
	for _, a := range RemoveArgs("x") {
		if a == "prune" || a == "-f" || a == "--force" || a == "-a" {
			t.Fatalf("a deletion must name exactly the volume it was asked for: %v", RemoveArgs("x"))
		}
	}
}

func TestRemoveVolumesAllSucceed(t *testing.T) {
	a, b := vol("a", 2_000_000, true, 0), vol("b", 500_000, true, 0)
	f := listFake(a, b)
	f.Results[rmKey("a")], f.Results[rmKey("b")] = runner.Result{Stdout: "a\n"}, runner.Result{Stdout: "b\n"}

	rep := RemoveVolumes(context.Background(), f, []Volume{a, b})

	if rep.Count(Removed) != 2 || rep.Count(Skipped) != 0 || rep.Count(Failed) != 0 {
		t.Fatalf("report: %+v", rep)
	}
	if got := rep.Freed(); !got.Known || got.Bytes != 2_500_000 {
		t.Fatalf("freed: %+v", got)
	}
	for _, r := range rep.Results {
		if !r.Result.OK() || r.Result.CommandLine() != "docker volume rm "+r.Volume.Name {
			t.Fatalf("every command must be returned for the log: %+v", r.Result)
		}
	}
}

// A volume that gained a container after it was marked is skipped without ever
// being sent to docker.
func TestRemoveVolumesSkipsOneThatBecameUsed(t *testing.T) {
	a, b := vol("a", 100, true, 0), vol("b", 100, true, 0)
	nowUsed := b
	nowUsed.Links = 1
	f := listFake(a, nowUsed)
	f.Results[rmKey("a")] = runner.Result{}

	rep := RemoveVolumes(context.Background(), f, []Volume{a, b})

	if rep.Results[0].Outcome != Removed || rep.Results[1].Outcome != Skipped {
		t.Fatalf("outcomes: %+v", rep.Results)
	}
	if !strings.Contains(rep.Results[1].Reason, "in use") {
		t.Fatalf("reason: %q", rep.Results[1].Reason)
	}
	for _, c := range f.Calls {
		if len(c) == 3 && c[2] == "b" {
			t.Fatalf("a volume that is now in use must never be sent to docker: %v", f.Calls)
		}
	}
	if got := rep.Freed(); got.Bytes != 100 {
		t.Fatalf("freed counts only what was removed: %+v", got)
	}
}

func TestRemoveVolumesDockerRefusalIsASkipNotAFailure(t *testing.T) {
	a := vol("a", 100, true, 0)
	f := listFake(a) // usage looked fine at re-read time
	f.Results[rmKey("a")] = runner.Result{ExitCode: 1, Err: errString("x"),
		Stderr: "Error response from daemon: remove a: volume is in use - [abc]"}

	rep := RemoveVolumes(context.Background(), f, []Volume{a})

	r := rep.Results[0]
	if r.Outcome != Skipped || !strings.Contains(r.Reason, "in use") || !strings.Contains(r.Raw, "volume is in use") {
		t.Fatalf("result: %+v", r)
	}
	if rep.Freed().Bytes != 0 || rep.Count(Failed) != 0 {
		t.Fatalf("a refusal is not a failure and frees nothing: %+v", rep)
	}
}

func TestRemoveVolumesContinuesPastAFailure(t *testing.T) {
	a, b, c := vol("a", 10, true, 0), vol("b", 20, true, 0), vol("c", 30, true, 0)
	f := listFake(a, b, c)
	f.Results[rmKey("a")] = runner.Result{}
	f.Results[rmKey("b")] = runner.Result{ExitCode: 1, Err: errString("x"), Stderr: "Error response from daemon: disk on fire"}
	f.Results[rmKey("c")] = runner.Result{}

	rep := RemoveVolumes(context.Background(), f, []Volume{a, b, c})

	if got := []RemoveOutcome{rep.Results[0].Outcome, rep.Results[1].Outcome, rep.Results[2].Outcome}; got[0] != Removed || got[1] != Failed || got[2] != Removed {
		t.Fatalf("outcomes: %v", got)
	}
	if rep.Results[1].Reason == "" || !strings.Contains(rep.Results[1].Raw, "disk on fire") {
		t.Fatalf("a failure needs its reason and raw text: %+v", rep.Results[1])
	}
	if rep.Freed().Bytes != 40 {
		t.Fatalf("freed: %+v", rep.Freed())
	}
}

func TestRemoveVolumesMissingVolumeIsASkip(t *testing.T) {
	a := vol("gone", 5, true, 0)
	f := listFake() // not on the machine any more
	rep := RemoveVolumes(context.Background(), f, []Volume{a})
	if rep.Results[0].Outcome != Skipped || !strings.Contains(rep.Results[0].Reason, "no longer exists") {
		t.Fatalf("result: %+v", rep.Results[0])
	}
	for _, c := range f.Calls {
		if c[0] == "volume" && c[1] == "rm" {
			t.Fatal("nothing to remove: docker must not be asked")
		}
	}
	// And when the re-read cannot tell, Docker's own answer decides.
	f = &runner.Fake{Results: map[string]runner.Result{
		rmKey("gone"): {ExitCode: 1, Err: errString("x"), Stderr: "Error response from daemon: get gone: no such volume"},
	}}
	rep = RemoveVolumes(context.Background(), f, []Volume{a})
	if rep.Results[0].Outcome != Skipped {
		t.Fatalf("result: %+v", rep.Results[0])
	}
}

// If usage cannot be re-read, deletion is not safe: Docker may refuse a volume
// that became used, so the volume is skipped with a reason instead.
func TestRemoveVolumesWhenTheRereadFails(t *testing.T) {
	a := vol("a", 7, true, 0)
	f := &runner.Fake{Results: map[string]runner.Result{
		"system df -v --format json": {ExitCode: 1, Err: errString("x")},
		"volume ls --format json":    {ExitCode: 1, Err: errString("x")},
	}}
	rep := RemoveVolumes(context.Background(), f, []Volume{a})
	if rep.Results[0].Outcome != Skipped || !strings.Contains(rep.Results[0].Reason, "usage") {
		t.Fatalf("result: %+v", rep.Results[0])
	}
	for _, call := range f.Calls {
		if strings.Join(call, " ") == "volume rm a" {
			t.Fatal("a volume with unknown usage must not be removed")
		}
	}
}

func TestRemoveVolumesFreedIsUnknownWhenARemovedSizeWas(t *testing.T) {
	a, b := vol("a", 100, true, 0), vol("b", 0, false, 0)
	f := listFake(a, b)
	f.Results[rmKey("a")], f.Results[rmKey("b")] = runner.Result{}, runner.Result{}
	rep := RemoveVolumes(context.Background(), f, []Volume{a, b})
	if rep.Freed().Known {
		t.Fatalf("an unknown size cannot be summed: %+v", rep.Freed())
	}
	if rep.Count(Removed) != 2 {
		t.Fatalf("both are still removed: %+v", rep)
	}
}

func TestRemoveVolumesNothingRequested(t *testing.T) {
	f := listFake()
	rep := RemoveVolumes(context.Background(), f, nil)
	if len(rep.Results) != 0 || !rep.Freed().Known || rep.Freed().Bytes != 0 {
		t.Fatalf("rep: %+v", rep)
	}
}

func TestRemoveOutcomeWording(t *testing.T) {
	for o, want := range map[RemoveOutcome]string{Removed: "removed", Skipped: "skipped", Failed: "failed"} {
		if o.String() != want {
			t.Errorf("%d: %q", o, o.String())
		}
	}
}

// Whatever the outcome, only `volume rm NAME` and read-only commands are issued.
func TestRemoveVolumesIssuesOnlyTheExpectedCommands(t *testing.T) {
	a := vol("a", 1, true, 0)
	f := listFake(a)
	f.Results[rmKey("a")] = runner.Result{}
	RemoveVolumes(context.Background(), f, []Volume{a})
	for _, c := range f.Calls {
		j := strings.Join(c, " ")
		switch {
		case j == "volume rm a", strings.HasPrefix(j, "system df"), strings.HasPrefix(j, "volume inspect"), strings.HasPrefix(j, "volume ls"):
		default:
			t.Fatalf("unexpected command: %s", j)
		}
		if strings.Contains(j, "prune") {
			t.Fatalf("prune must never be used: %s", j)
		}
	}
}
