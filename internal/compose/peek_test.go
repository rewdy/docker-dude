package compose

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rewdy/docker-dude/internal/runner"
)

var fixedNow = func() time.Time { return time.Unix(1_700_000_000, 42) }

func helperOK(img string) map[string]runner.Result {
	return map[string]runner.Result{"image inspect --format {{.Id}} " + img: {Stdout: "sha256:abc"}}
}

func TestPickHelperPrefersBusyboxThenAlpineAndNeverPulls(t *testing.T) {
	f := &runner.Fake{Results: helperOK("alpine:latest")}
	if got := PickHelper(context.Background(), f); got != "alpine:latest" {
		t.Fatalf("got %q", got)
	}
	for _, c := range f.Calls {
		if c[0] == "pull" || c[0] == "run" || c[0] == "create" {
			t.Fatalf("picking a helper must only inspect: %v", c)
		}
	}
	if got := PickHelper(context.Background(), &runner.Fake{Results: helperOK("busybox:latest")}); got != "busybox:latest" {
		t.Fatalf("busybox comes first: %q", got)
	}
	if got := PickHelper(context.Background(), &runner.Fake{}); got != "" {
		t.Fatalf("no helper: %q", got)
	}
	if !reflect.DeepEqual(HelperImages(), []string{"busybox:latest", "alpine:latest", "alpine:3"}) {
		t.Fatalf("order: %v", HelperImages())
	}
}

// The safety properties are in the argv: read-only, no network, removed on exit.
func TestPeekArgsAreReadOnlyIsolatedAndSelfCleaning(t *testing.T) {
	args := PeekArgs("my vol", "busybox:latest", "docker-dude-peek-1")
	joined := strings.Join(args, " ")
	for _, want := range []string{"--rm", "--network none", "--name docker-dude-peek-1", "-v my vol:/v:ro", "busybox:latest"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %v", want, args)
		}
	}
	for _, bad := range []string{":rw", "--privileged", "--network host", "--volumes-from", "pull"} {
		if strings.Contains(joined, bad) {
			t.Errorf("unsafe flag %q in %v", bad, args)
		}
	}
	if args[0] != "run" {
		t.Fatalf("argv: %v", args)
	}
}

func TestParsePeekRealOutput(t *testing.T) {
	p, err := ParsePeek(string(fixture(t, "peek_data.txt")))
	if err != nil {
		t.Fatal(err)
	}
	if p.Empty || len(p.Entries) != 3 || p.Total != 2264*1024 {
		t.Fatalf("peek: %+v", p)
	}
	if p.Entries[0].Name != "blob" || p.Entries[0].Bytes != 1956*1024 {
		t.Fatalf("largest first: %+v", p.Entries)
	}
	for i := 1; i < len(p.Entries); i++ {
		if p.Entries[i].Bytes > p.Entries[i-1].Bytes {
			t.Fatalf("not sorted largest first: %+v", p.Entries)
		}
	}
}

func TestParsePeekEmptyVolume(t *testing.T) {
	p, err := ParsePeek(string(fixture(t, "peek_empty.txt")))
	if err != nil || !p.Empty || len(p.Entries) != 0 || p.Total != 4*1024 {
		t.Fatalf("p=%+v err=%v", p, err)
	}
}

func TestParsePeekKeepsNamesWithSpacesAndDotfiles(t *testing.T) {
	p, err := ParsePeek(string(fixture(t, "peek_odd_names.txt")))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range p.Entries {
		got[e.Name] = true
	}
	for _, want := range []string{"dir with space", "my file.txt", ".hidden"} {
		if !got[want] {
			t.Errorf("lost %q: %v", want, p.Entries)
		}
	}
}

func TestParsePeekRejectsGarbageAndMissingTotal(t *testing.T) {
	for _, in := range []string{"no tab here", "abc\t.", "-4\t.", "5\t./a\n"} {
		if _, err := ParsePeek(in); err == nil {
			t.Errorf("%q should be rejected", in)
		}
	}
	if _, err := ParsePeek(""); err == nil {
		t.Error("an empty listing has no total and is not a valid peek")
	}
	// du's own complaints arrive on the same stream and must not be taken as entries.
	if _, err := ParsePeek("du: can't open './x': Permission denied\n10\t."); err == nil {
		t.Error("an error line is not an entry")
	}
}

func peekFake(t *testing.T, run runner.Result) (*runner.Fake, string) {
	t.Helper()
	f := &runner.Fake{Results: helperOK("busybox:latest")}
	f.Results["volume inspect --format {{.Name}} v"] = runner.Result{Stdout: "v"}
	name := peekName("v", fixedNow())
	f.Results[strings.Join(PeekArgs("v", "busybox:latest", name), " ")] = run
	return f, name
}

func TestPeekVolumeSuccess(t *testing.T) {
	f, _ := peekFake(t, runner.Result{Stdout: string(fixture(t, "peek_data.txt"))})
	p, res, err := PeekVolume(context.Background(), f, "v", fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if p.Volume != "v" || p.Helper != "busybox:latest" || len(p.Entries) != 3 {
		t.Fatalf("peek: %+v", p)
	}
	if !strings.HasPrefix(p.Command, "docker run --rm --name docker-dude-peek-") || !strings.Contains(p.Command, "-v v:/v:ro") {
		t.Fatalf("the exact command must be returned for the log: %q", p.Command)
	}
	if !res.OK() {
		t.Fatalf("res: %+v", res)
	}
	for _, c := range f.Calls {
		if c[0] == "rm" {
			t.Fatalf("a clean run needs no cleanup call: %v", c)
		}
	}
}

func TestPeekVolumeWithoutHelperDoesNotPull(t *testing.T) {
	f := &runner.Fake{}
	_, _, err := PeekVolume(context.Background(), f, "v", fixedNow)
	pe, ok := err.(*PeekError)
	if !ok || pe.Kind != PeekNoHelper {
		t.Fatalf("err=%v", err)
	}
	for _, want := range []string{"busybox:latest", "alpine:latest", "never pulls"} {
		if !strings.Contains(pe.Message(), want) {
			t.Errorf("message missing %q: %s", want, pe.Message())
		}
	}
	for _, c := range f.Calls {
		if c[0] == "pull" || c[0] == "run" {
			t.Fatalf("must not run or pull without a helper: %v", c)
		}
	}
}

func TestPeekVolumeFailureRemovesAnyLeftoverContainer(t *testing.T) {
	f, name := peekFake(t, runner.Result{ExitCode: 125, Err: errString("x"), Stderr: "docker: Error response from daemon: boom\nmore"})
	_, _, err := PeekVolume(context.Background(), f, "v", fixedNow)
	pe, ok := err.(*PeekError)
	if !ok || pe.Kind != PeekFailed || !strings.Contains(pe.Message(), "boom") || strings.Contains(pe.Message(), "more") {
		t.Fatalf("err=%v", err)
	}
	cleaned := false
	for _, c := range f.Calls {
		if reflect.DeepEqual(c, []string{"rm", "-f", name}) {
			cleaned = true
		}
	}
	if !cleaned {
		t.Fatalf("no container may be left behind: %v", f.Calls)
	}
}

func TestPeekVolumeNoSuchVolume(t *testing.T) {
	f, _ := peekFake(t, runner.Result{ExitCode: 125, Err: errString("x"), Stderr: "docker: Error response from daemon: get v: no such volume"})
	_, _, err := PeekVolume(context.Background(), f, "v", fixedNow)
	if pe, ok := err.(*PeekError); !ok || pe.Kind != PeekNoVolume {
		t.Fatalf("err=%v", err)
	}
}

func TestPeekVolumeTimeoutRemovesTheHelperByName(t *testing.T) {
	f, name := peekFake(t, runner.Result{ExitCode: -1, Err: context.DeadlineExceeded})
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the executor sees an expired context, as it would after PeekTimeout
	_, _, err := PeekVolume(ctx, f, "v", fixedNow)
	pe, ok := err.(*PeekError)
	if !ok || pe.Kind != PeekTimedOut {
		t.Fatalf("err=%v", err)
	}
	if !strings.Contains(pe.Message(), "very large") {
		t.Fatalf("message: %s", pe.Message())
	}
	cleaned := false
	for _, c := range f.Calls {
		if reflect.DeepEqual(c, []string{"rm", "-f", name}) {
			cleaned = true
		}
	}
	if !cleaned {
		t.Fatalf("a timed-out helper must be removed by name: %v", f.Calls)
	}
}

func TestPeekVolumeGarbageOutputIsAFailureNotACrash(t *testing.T) {
	f, _ := peekFake(t, runner.Result{Stdout: "complete nonsense"})
	if _, _, err := PeekVolume(context.Background(), f, "v", fixedNow); err == nil {
		t.Fatal("unparseable output must be reported")
	}
}

func TestPeekNamesAreUniqueAcrossCalls(t *testing.T) {
	a := peekName("v", time.Unix(1, 1))
	b := peekName("v", time.Unix(1, 2))
	if a == b || !strings.HasPrefix(a, "docker-dude-peek-") {
		t.Fatalf("%q %q", a, b)
	}
}

func TestPeekLimitIsInTheScript(t *testing.T) {
	if got := strings.Join(PeekArgs("v", "busybox:latest", "n"), " "); !strings.Contains(got, "head -201") {
		t.Fatalf("a huge volume must not flood the app: %s", got)
	}
}

// docker run -v NAME creates a missing volume, so existence is checked first and
// the helper is never started for a volume that is not there.
func TestPeekVolumeNeverCreatesAMissingVolume(t *testing.T) {
	f := &runner.Fake{Results: helperOK("busybox:latest")}
	f.Results["volume inspect --format {{.Name}} ghost"] = runner.Result{
		ExitCode: 1, Err: errString("x"), Stderr: "Error response from daemon: get ghost: no such volume"}

	_, _, err := PeekVolume(context.Background(), f, "ghost", fixedNow)

	pe, ok := err.(*PeekError)
	if !ok || pe.Kind != PeekNoVolume || !strings.Contains(pe.Message(), "no longer exists") {
		t.Fatalf("err=%v", err)
	}
	for _, c := range f.Calls {
		if c[0] == "run" {
			t.Fatalf("docker run would have created the volume: %v", c)
		}
	}
}
