package fresh

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/explain"
	"github.com/rewdy/docker-dude/internal/runner"
)

var t0 = time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)

type errString string

func (e errString) Error() string { return string(e) }

func digest(n int) string { return fmt.Sprintf("sha256:%064d", n) }

func manifestJSON(d string) string {
	return `{"digest":"` + d + `","mediaType":"application/vnd.oci.image.manifest.v1+json"}`
}

func img(ref string, localDigest string) compose.ServiceImage {
	return compose.ServiceImage{
		Service: ref, Ref: ref, ImageID: "sha256:img", ContainerID: "sha256:img",
		Digests: []string{localDigest}, Created: t0.Add(-100 * 24 * time.Hour),
		Platform: compose.Platform{OS: "linux", Arch: "arm64", Variant: "v8"},
	}
}

// ---- 2.1 status derivation ------------------------------------------------

func TestDeriveTable(t *testing.T) {
	up := func(s compose.Upstream) compose.UpstreamResult { return compose.UpstreamResult{State: s} }
	base := img("a:1", digest(1))
	notLocal := base
	notLocal.ImageID = ""
	recreate := base
	recreate.ContainerID = "sha256:older"
	built := base
	built.Built = true
	built.Digests = nil

	cases := []struct {
		name string
		f    Facts
		want Status
	}{
		{"current", Facts{Image: base, Upstream: up(compose.UpstreamCurrent), Checked: true}, Current},
		{"newer", Facts{Image: base, Upstream: up(compose.UpstreamNewer), Checked: true}, Newer},
		{"unknown answer", Facts{Image: base, Upstream: up(compose.UpstreamUnknown), Checked: true}, Unknown},
		{"not checked yet", Facts{Image: base}, Unknown},
		{"built", Facts{Image: built, Upstream: up(compose.UpstreamUnknown), Checked: true}, BuiltLocally},
		{"built, unchecked", Facts{Image: built}, BuiltLocally},
		{"not on disk", Facts{Image: notLocal, Upstream: up(compose.UpstreamNewer), Checked: true}, NotOnDisk},
		{"recreate beats newer", Facts{Image: recreate, Upstream: up(compose.UpstreamNewer), Checked: true}, RecreateNeeded},
		{"recreate beats current", Facts{Image: recreate, Upstream: up(compose.UpstreamCurrent), Checked: true}, RecreateNeeded},
		{"recreate beats built", Facts{Image: func() compose.ServiceImage { b := built; b.ContainerID = "sha256:older"; return b }()}, RecreateNeeded},
		{"newer beats built", Facts{Image: built, Upstream: up(compose.UpstreamNewer), Checked: true}, Newer},
		{"stale upstream result ignored until checked", Facts{Image: base, Upstream: up(compose.UpstreamNewer)}, Unknown},
	}
	for _, c := range cases {
		if got := Derive(c.f); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestEveryStatusHasWording(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range All() {
		w := s.String()
		if w == "" || seen[w] {
			t.Errorf("status %d: empty or duplicate wording %q", s, w)
		}
		seen[w] = true
	}
	if len(All()) != 6 {
		t.Fatalf("expected 6 statuses, got %d", len(All()))
	}
}

// ---- 2.3 age --------------------------------------------------------------

func TestFormatAge(t *testing.T) {
	const day = 24 * time.Hour
	cases := map[time.Duration]string{
		0: "-", -time.Hour: "-", 10 * time.Second: "1m", 5 * time.Minute: "5m", 3 * time.Hour: "3h",
		23*time.Hour + 59*time.Minute: "23h", day: "1d", 12 * day: "12d", 59 * day: "59d",
		60 * day: "60d", 70 * day: "70d", 89 * day: "89d", 90 * day: "3mo", 200 * day: "6mo", 400 * day: "13mo", 800 * day: "2y",
	}
	for d, want := range cases {
		if got := FormatAge(d); got != want {
			t.Errorf("FormatAge(%v)=%q want %q", d, got, want)
		}
	}
}

func TestAgeIgnoresFutureAndZero(t *testing.T) {
	if Age(time.Time{}, t0) != 0 {
		t.Fatal("zero creation time")
	}
	if Age(t0.Add(time.Hour), t0) != 0 {
		t.Fatal("clock skew must not give a negative age")
	}
	if Age(t0.Add(-70*24*time.Hour), t0) != 70*24*time.Hour {
		t.Fatal("age is time since creation")
	}
}

func TestAgeCautionBoundary(t *testing.T) {
	mk := func(days float64, up compose.Upstream, checked bool) Facts {
		i := img("a:1", digest(1))
		i.Created = t0.Add(-time.Duration(days * float64(24*time.Hour)))
		return Facts{Image: i, Upstream: compose.UpstreamResult{State: up}, Checked: checked}
	}
	cases := []struct {
		name string
		f    Facts
		want bool
	}{
		{"just under 60d, unknown", mk(59.9, compose.UpstreamUnknown, true), false},
		{"just over 60d, unknown", mk(60.1, compose.UpstreamUnknown, true), true},
		{"exactly 60d is not over", mk(60, compose.UpstreamUnknown, true), false},
		{"old but confirmed current", mk(400, compose.UpstreamCurrent, true), false},
		{"old and newer available", mk(400, compose.UpstreamNewer, true), false},
		{"old, not checked yet", mk(100, compose.UpstreamUnknown, false), true},
	}
	for _, c := range cases {
		if got := AgeCaution(c.f, t0); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
	built := mk(100, compose.UpstreamUnknown, true)
	built.Image.Built = true
	if AgeCaution(built, t0) {
		t.Error("a built image is not 'stale' for its age")
	}
}

// ---- 2.2 checker ----------------------------------------------------------

// gate is an Executor whose calls block until released, recording concurrency.
type gate struct {
	mu      sync.Mutex
	calls   map[string]int
	cur     int
	peak    int
	release chan struct{}
	results map[string]runner.Result
	started chan string
}

func newGate() *gate {
	return &gate{calls: map[string]int{}, release: make(chan struct{}), results: map[string]runner.Result{}, started: make(chan string, 64)}
}

func (g *gate) Run(ctx context.Context, args ...string) runner.Result {
	ref := args[3] // buildx imagetools inspect REF ...
	g.mu.Lock()
	g.calls[ref]++
	g.cur++
	g.peak = max(g.peak, g.cur)
	r, ok := g.results[ref]
	g.mu.Unlock()
	g.started <- ref
	select {
	case <-g.release:
	case <-ctx.Done():
		g.mu.Lock()
		g.cur--
		g.mu.Unlock()
		return runner.Result{ExitCode: -1, Err: ctx.Err(), Stderr: "context deadline exceeded"}
	}
	g.mu.Lock()
	g.cur--
	g.mu.Unlock()
	if !ok {
		r = runner.Result{Stdout: manifestJSON(digest(1))}
	}
	return r
}

func (g *gate) count(ref string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls[ref]
}

func (g *gate) total() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for _, c := range g.calls {
		n += c
	}
	return n
}

func TestCheckerReportsCurrentAndNewer(t *testing.T) {
	g := newGate()
	close(g.release)
	c := NewChecker(g, func() time.Time { return t0 })

	if got := c.Check(context.Background(), img("a:1", digest(1))); got.State != compose.UpstreamCurrent {
		t.Fatalf("current: %+v", got)
	}
	if got := c.Check(context.Background(), img("b:1", digest(999))); got.State != compose.UpstreamNewer {
		t.Fatalf("newer: %+v", got)
	}
}

func TestCheckerCapsConcurrency(t *testing.T) {
	g := newGate()
	c := NewChecker(g, func() time.Time { return t0 })

	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Check(context.Background(), img(fmt.Sprintf("img%d:1", i), digest(1)))
		}()
	}
	for range MaxConcurrent { // the first batch fills every slot
		<-g.started
	}
	select {
	case ref := <-g.started:
		t.Fatalf("a fifth request started while %d were in flight: %s", MaxConcurrent, ref)
	case <-time.After(80 * time.Millisecond):
	}
	close(g.release)
	wg.Wait()

	if g.peak > MaxConcurrent {
		t.Fatalf("peak concurrency %d exceeds cap %d", g.peak, MaxConcurrent)
	}
	if g.total() != 12 {
		t.Fatalf("every distinct reference is still checked: %d", g.total())
	}
}

func TestCheckerDeduplicatesByReference(t *testing.T) {
	g := newGate()
	c := NewChecker(g, func() time.Time { return t0 })

	var wg sync.WaitGroup
	results := make([]compose.UpstreamResult, 8)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			si := img("shared:1", digest(1))
			si.Service = fmt.Sprintf("svc%d", i) // eight services, one image
			results[i] = c.Check(context.Background(), si)
		}()
	}
	<-g.started
	time.Sleep(60 * time.Millisecond) // let the other seven join the request
	close(g.release)
	wg.Wait()

	if n := g.count("shared:1"); n != 1 {
		t.Fatalf("eight services on one image made %d requests", n)
	}
	for i, r := range results {
		if r.State != compose.UpstreamCurrent {
			t.Errorf("caller %d: %+v", i, r)
		}
	}
}

func TestCheckerCachesForTenMinutes(t *testing.T) {
	g := newGate()
	close(g.release)
	now := t0
	c := NewChecker(g, func() time.Time { return now })
	si := img("a:1", digest(1))

	c.Check(context.Background(), si)
	now = t0.Add(SuccessTTL - time.Second)
	c.Check(context.Background(), si)
	if g.count("a:1") != 1 {
		t.Fatalf("answer inside the TTL must be reused: %d requests", g.count("a:1"))
	}
	if r, ok := c.Cached(si); !ok || r.State != compose.UpstreamCurrent {
		t.Fatalf("Cached inside TTL: %+v %v", r, ok)
	}

	now = t0.Add(SuccessTTL + time.Second)
	if _, ok := c.Cached(si); ok {
		t.Fatal("Cached must not return an expired answer")
	}
	c.Check(context.Background(), si)
	if g.count("a:1") != 2 {
		t.Fatalf("an expired answer must be re-fetched: %d", g.count("a:1"))
	}
}

func TestCheckerCachedMakesNoRequest(t *testing.T) {
	g := newGate()
	c := NewChecker(g, func() time.Time { return t0 })
	if _, ok := c.Cached(img("never:1", digest(1))); ok {
		t.Fatal("nothing cached yet")
	}
	if g.total() != 0 {
		t.Fatal("Cached must never contact a registry")
	}
}

func TestCheckerResetForcesRecheck(t *testing.T) {
	g := newGate()
	close(g.release)
	c := NewChecker(g, func() time.Time { return t0 })
	si := img("a:1", digest(1))

	c.Check(context.Background(), si)
	c.Reset()
	if _, ok := c.Cached(si); ok {
		t.Fatal("Reset must discard answers")
	}
	c.Check(context.Background(), si)
	if g.count("a:1") != 2 {
		t.Fatalf("re-check must ask the registry again: %d", g.count("a:1"))
	}
}

func TestCheckerFailuresAreCachedBriefly(t *testing.T) {
	g := newGate()
	close(g.release)
	g.results["dead:1"] = runner.Result{ExitCode: 1, Err: errString("x"), Stderr: "dial tcp: lookup dead: no such host"}
	now := t0
	c := NewChecker(g, func() time.Time { return now })
	si := img("dead:1", digest(1))

	if r := c.Check(context.Background(), si); r.State != compose.UpstreamUnknown || r.Reason != compose.ReasonUnreachable {
		t.Fatalf("got %+v", r)
	}
	c.Check(context.Background(), si)
	if g.count("dead:1") != 1 {
		t.Fatal("a failure must not be retried immediately")
	}
	now = t0.Add(FailureTTL + time.Second)
	c.Check(context.Background(), si)
	if g.count("dead:1") != 2 {
		t.Fatal("a failure must be retried after a short while, not held for ten minutes")
	}
}

func TestCheckerTimeoutBecomesUnknown(t *testing.T) {
	g := newGate() // never released: the per-check timeout must end the wait
	c := NewChecker(g, func() time.Time { return t0 })
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()

	start := time.Now()
	r := c.Check(ctx, img("slow:1", digest(1)))
	if time.Since(start) > 3*time.Second {
		t.Fatal("check did not honour its deadline")
	}
	if r.State != compose.UpstreamUnknown || r.Reason != compose.ReasonUnreachable {
		t.Fatalf("got %+v", r)
	}
	if _, ok := c.Cached(img("slow:1", digest(1))); ok {
		t.Fatal("a caller's own cancellation says nothing about the registry and must not be cached")
	}
}

func TestCheckerNeverContactsRegistryForUncomparableImages(t *testing.T) {
	g := newGate()
	c := NewChecker(g, func() time.Time { return t0 })

	built := img("app", digest(1))
	built.Built = true
	noDigest := img("loaded:1", "")
	noDigest.Digests = nil
	for _, si := range []compose.ServiceImage{built, noDigest, {}} {
		r := c.Check(context.Background(), si)
		if r.State != compose.UpstreamUnknown || r.Reason != compose.ReasonNoDigest {
			t.Errorf("%+v -> %+v", si.Ref, r)
		}
		if _, ok := c.Cached(si); !ok {
			t.Errorf("%+v: an uncomparable image has an immediate answer", si.Ref)
		}
	}
	if g.total() != 0 {
		t.Fatalf("registry contacted for images that cannot be compared: %d", g.total())
	}
}

// The checker returns only a verdict, never a runner.Result, so there is nothing
// a caller could append to the command log. This pins that at compile time.
func TestCheckerAPIExposesNoCommandResults(t *testing.T) {
	var _ func(context.Context, compose.ServiceImage) compose.UpstreamResult = (&Checker{}).Check
	var _ func(compose.ServiceImage) (compose.UpstreamResult, bool) = (&Checker{}).Cached
}

func TestCheckerIsRaceFree(t *testing.T) {
	g := newGate()
	close(g.release)
	var n atomic.Int32
	c := NewChecker(g, func() time.Time { n.Add(1); return t0 })
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			si := img(fmt.Sprintf("r%d:1", i%5), digest(1))
			c.Check(context.Background(), si)
			c.Cached(si)
			if i%10 == 0 {
				c.Reset()
			}
		}()
	}
	wg.Wait()
	if !strings.Contains(fmt.Sprint(g.total() > 0), "true") {
		t.Fatal("no requests made")
	}
}

// Every status the engine can produce must have an explainer, or the `?` key
// would show nothing for that row.
func TestEveryStatusHasAnExplainer(t *testing.T) {
	for _, s := range All() {
		if _, ok := explain.For(s.Key()); !ok {
			t.Errorf("status %q (%s) has no explainer", s, s.Key())
		}
	}
}

func TestCheckerForgetDropsOnlyThatReference(t *testing.T) {
	g := newGate()
	close(g.release)
	c := NewChecker(g, func() time.Time { return t0 })
	a, b := img("a:1", digest(1)), img("b:1", digest(1))
	c.Check(context.Background(), a)
	c.Check(context.Background(), b)

	c.Forget("a:1")

	if _, ok := c.Cached(a); ok {
		t.Fatal("a should be forgotten")
	}
	if _, ok := c.Cached(b); !ok {
		t.Fatal("b must be kept")
	}
	c.Check(context.Background(), a)
	if g.count("a:1") != 2 || g.count("b:1") != 1 {
		t.Fatalf("a=%d b=%d", g.count("a:1"), g.count("b:1"))
	}
	c.Forget("never-seen:1") // must not panic
}
