package ui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
)

// fakeImages serves canned image facts and environment checks.
type fakeImages struct {
	mu     sync.Mutex
	list   map[string][]compose.ServiceImage
	env    map[string]compose.EnvProblem
	err    error
	envErr error
	nImg   int
	nEnv   int
	stacks []string // stacks asked about, in order
}

func (f *fakeImages) Images(_ context.Context, s compose.Stack, _ []compose.Container) ([]compose.ServiceImage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nImg++
	f.stacks = append(f.stacks, s.Name)
	return f.list[s.Name], f.err
}

func (f *fakeImages) Env(_ context.Context, s compose.Stack) (compose.EnvProblem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nEnv++
	return f.env[s.Name], f.envErr
}

// fakeChecker answers from a map keyed by reference and counts requests.
type fakeChecker struct {
	mu      sync.Mutex
	answers map[string]compose.UpstreamResult
	cache   map[string]compose.UpstreamResult
	calls   map[string]int
	resets  int

	forgotten []string
}

func newFakeChecker(a map[string]compose.UpstreamResult) *fakeChecker {
	return &fakeChecker{answers: a, cache: map[string]compose.UpstreamResult{}, calls: map[string]int{}}
}

func (c *fakeChecker) Check(_ context.Context, si compose.ServiceImage) compose.UpstreamResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls[si.Ref]++
	r, ok := c.answers[si.Ref]
	if !ok {
		r = compose.UpstreamResult{Reason: compose.ReasonUnreachable}
	}
	c.cache[si.Ref] = r
	return r
}

func (c *fakeChecker) Cached(si compose.ServiceImage) (compose.UpstreamResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.cache[si.Ref]
	return r, ok
}

func (c *fakeChecker) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache = map[string]compose.UpstreamResult{}
	c.resets++
}

func (c *fakeChecker) Forget(ref string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.cache, ref)
	c.forgotten = append(c.forgotten, ref)
}

func (c *fakeChecker) total() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, v := range c.calls {
		n += v
	}
	return n
}

func svcImg(svc, ref string, ageDays int) compose.ServiceImage {
	return compose.ServiceImage{
		Service: svc, Ref: ref, ImageID: "sha256:" + svc, ContainerID: "sha256:" + svc,
		Created: time.Now().Add(-time.Duration(ageDays) * 24 * time.Hour), Size: 1000000,
		Digests: []string{"sha256:" + svc},
	}
}

func withImages(t *testing.T) (Model, *fakeImages, *fakeChecker) {
	t.Helper()
	m, _, _ := withActions(t)
	fi := &fakeImages{
		list: map[string][]compose.ServiceImage{
			"vylor-chat-api": {svcImg("redis", "valkey:8-alpine", 70), svcImg("nginx", "nginx:alpine", 5)},
			"other-stack":    {svcImg("db", "postgres:16", 2)},
		},
		env: map[string]compose.EnvProblem{},
	}
	fc := newFakeChecker(map[string]compose.UpstreamResult{
		"valkey:8-alpine": {State: compose.UpstreamNewer},
		"nginx:alpine":    {State: compose.UpstreamCurrent},
		"postgres:16":     {State: compose.UpstreamCurrent},
	})
	return m.WithImages(fi, fc), fi, fc
}

// selectImage focuses the images table and moves to the named service.
func selectImage(t *testing.T, m Model, svc string) Model {
	t.Helper()
	if m.focus != paneContainers {
		m = run(t, m, key("tab"))
	}
	for range len(m.images.rows) {
		if r, ok := m.images.selected(); ok && r.Image.Service == svc {
			return m
		}
		m = run(t, m, key("down"))
	}
	t.Fatalf("service %q not found in %+v", svc, m.images.rows)
	return m
}

func rowFor(m Model, svc string) (imageRow, bool) {
	for _, r := range m.images.rows {
		if r.Image.Service == svc {
			return r, true
		}
	}
	return imageRow{}, false
}

// ---- 3.2 toggle -----------------------------------------------------------

func TestImagesKeyOpensViewAndShowsRows(t *testing.T) {
	m, fi, _ := withImages(t)
	m = run(t, m, key("i"))

	if m.mode != modeImages {
		t.Fatal("i should open the images view")
	}
	v := m.View()
	for _, want := range []string{"IMAGES - vylor-chat-api", "redis", "nginx", "newer available", "current", "70d"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "CONTAINERS - ") {
		t.Errorf("containers title should be replaced:\n%s", v)
	}
	if fi.nImg != 1 {
		t.Fatalf("one images load expected, got %d", fi.nImg)
	}
}

func TestImagesKeyTogglesBackWithSameStackAndSelection(t *testing.T) {
	m, _, _ := withImages(t)
	m = run(t, m, key("tab"))
	m = run(t, m, key("down")) // nginx
	cont, stack := m.table.sel, m.stacks.selectedName()

	m = run(t, m, key("i"))
	m = run(t, m, key("i"))

	if m.mode != modeContainers {
		t.Fatal("second i returns to containers")
	}
	if m.table.sel != cont || m.stacks.selectedName() != stack {
		t.Fatalf("selection changed across the toggle: container %d->%d stack %s->%s", cont, m.table.sel, stack, m.stacks.selectedName())
	}
	if !strings.Contains(m.View(), "CONTAINERS - vylor-chat-api") {
		t.Fatalf("containers table not restored:\n%s", m.View())
	}
}

func TestImagesViewHintsAndNoActionKeys(t *testing.T) {
	m, _, _ := withImages(t)
	m = run(t, m, key("i"))

	keys := strings.Join(hintKeys(m), " ")
	for _, k := range []string{"c", "i", "enter", "?", "q"} {
		if !strings.Contains(" "+keys+" ", " "+k+" ") {
			t.Errorf("images hints missing %q: %s", k, keys)
		}
	}
	if strings.Contains(" "+keys+" ", " r ") || strings.Contains(" "+keys+" ", " s ") {
		t.Errorf("container-only keys must not be advertised here: %s", keys)
	}

	// And they must not act: restart/pause/shell would hit the wrong thing in this view.
	fa := m.act.(*fakeActions)
	for _, k := range []string{"r", "p", "s"} {
		m = run(t, m, key(k))
		if !strings.Contains(m.notice.text, "Press i") {
			t.Errorf("%s: expected guidance, got %q", k, m.notice.text)
		}
	}
	if len(fa.called()) != 0 {
		t.Fatalf("no action may run from the images view: %v", fa.called())
	}
}

func TestImagesViewWithNoStack(t *testing.T) {
	be := newBackend()
	be.stacks = nil
	m, _ := boot(t, be)
	m = m.WithImages(&fakeImages{}, newFakeChecker(nil))
	m = run(t, m, key("i"))
	if !strings.Contains(m.View(), "select a stack to see its images") {
		t.Fatalf("empty state missing:\n%s", m.View())
	}
}

func TestImagesUnavailableWithoutSource(t *testing.T) {
	m, _, _ := withActions(t) // no WithImages
	m = run(t, m, key("i"))
	if m.mode != modeContainers || !strings.Contains(m.notice.text, "unavailable") {
		t.Fatalf("mode=%v notice=%q", m.mode, m.notice.text)
	}
}

func TestSwitchingStackInImagesViewShowsOnlyThatStacksImages(t *testing.T) {
	m, _, _ := withImages(t)
	m = run(t, m, key("i"))
	m = run(t, m, key("down")) // stacks pane focused: select other-stack

	if m.stacks.selectedName() != "other-stack" {
		t.Fatalf("got %q", m.stacks.selectedName())
	}
	if _, stale := rowFor(m, "redis"); stale {
		t.Fatal("previous stack's image leaked into the new stack's view")
	}
	if _, ok := rowFor(m, "db"); !ok {
		t.Fatalf("new stack's image missing: %+v", m.images.rows)
	}
	if !strings.Contains(m.View(), "IMAGES - other-stack") {
		t.Fatalf("title: \n%s", m.View())
	}
}

func TestLateImagesForAnotherStackAreIgnored(t *testing.T) {
	m, _, _ := withImages(t)
	m = run(t, m, key("i"))
	m = run(t, m, imagesMsg{stack: "other-stack", list: []compose.ServiceImage{svcImg("zzz", "z:1", 1)}})
	if _, ok := rowFor(m, "zzz"); ok {
		t.Fatal("a response for a stack that is not selected must be dropped")
	}
	m = run(t, m, upstreamMsg{stack: "other-stack", service: "redis", ref: "valkey:8-alpine", res: compose.UpstreamResult{State: compose.UpstreamCurrent}})
	if r, _ := rowFor(m, "redis"); r.Upstream.State == compose.UpstreamCurrent {
		t.Fatal("upstream answer for another stack must be dropped")
	}
}

// ---- 3.3 async upstream ---------------------------------------------------

func TestUpstreamAnswersArriveAndRowsResolve(t *testing.T) {
	m, _, fc := withImages(t)
	m = run(t, m, key("i"))

	redis, _ := rowFor(m, "redis")
	if !redis.Checked || redis.Pending || redis.Upstream.State != compose.UpstreamNewer {
		t.Fatalf("redis should be resolved as newer: %+v", redis)
	}
	if fc.total() != 2 {
		t.Fatalf("one request per distinct image, got %d", fc.total())
	}
}

func TestRowsShowCheckingWhileRequestsAreInFlight(t *testing.T) {
	m, _, _ := withImages(t)
	// Feed local facts without executing the follow-up checks.
	nm, cmd := m.Update(key("i"))
	m = nm.(Model)
	msg := cmd() // batch of loadImages + env
	var imgs imagesMsg
	for _, c := range msg.(tea.BatchMsg) {
		if im, ok := c().(imagesMsg); ok {
			imgs = im
		}
	}
	nm, checks := m.Update(imgs)
	m = nm.(Model)

	if checks == nil {
		t.Fatal("registry checks should be scheduled")
	}
	for _, r := range m.images.rows {
		if !r.Pending || r.Checked {
			t.Fatalf("%s should be pending: %+v", r.Image.Service, r)
		}
	}
	if v := m.View(); !strings.Contains(v, "checking...") {
		t.Fatalf("pending rows must say so:\n%s", v)
	}
	// Input still works while checks are outstanding.
	nm, _ = m.Update(key("tab"))
	if nm.(Model).focus != paneContainers {
		t.Fatal("UI must stay responsive while checks run")
	}
}

func TestSecondOpenUsesCachedAnswersWithoutNewRequests(t *testing.T) {
	m, _, fc := withImages(t)
	m = run(t, m, key("i"))
	before := fc.total()
	m = run(t, m, key("i")) // back
	m = run(t, m, key("i")) // open again

	if fc.total() != before {
		t.Fatalf("re-opening within the TTL made %d new requests", fc.total()-before)
	}
	if r, _ := rowFor(m, "redis"); !r.Checked || r.Pending {
		t.Fatalf("cached answers should show immediately: %+v", r)
	}
}

func TestRecheckDiscardsCacheAndAsksAgain(t *testing.T) {
	m, _, fc := withImages(t)
	m = run(t, m, key("i"))
	before := fc.total()

	m = run(t, m, key("c"))

	if fc.resets != 1 {
		t.Fatalf("cache not reset: %d", fc.resets)
	}
	if fc.total() != before+2 {
		t.Fatalf("every pulled image is checked again: %d -> %d", before, fc.total())
	}
}

func TestRecheckOnlyInImagesView(t *testing.T) {
	m, _, fc := withImages(t)
	m = run(t, m, key("c"))
	if fc.resets != 0 || fc.total() != 0 {
		t.Fatal("c must do nothing outside the images view")
	}
}

func TestUnreachableRegistryKeepsViewWorkingWithoutErrorBanner(t *testing.T) {
	m, _, fc := withImages(t)
	fc.answers = map[string]compose.UpstreamResult{} // every check fails
	m = run(t, m, key("i"))

	r, _ := rowFor(m, "redis")
	if r.Upstream.State != compose.UpstreamUnknown || r.Upstream.Reason != compose.ReasonUnreachable {
		t.Fatalf("got %+v", r.Upstream)
	}
	v := m.View()
	if !strings.Contains(v, "unknown") || !strings.Contains(v, "70d") {
		t.Fatalf("unknown status with age expected:\n%s", v)
	}
	if m.notice.isErr || m.notice.text != "" {
		t.Fatalf("no error banner for an unreachable registry: %+v", m.notice)
	}
	if len(m.log) != 0 {
		t.Fatalf("registry checks must never reach the command log: %v", m.log)
	}
}

func TestRegistryChecksNeverAppearInTheLog(t *testing.T) {
	m, _, _ := withImages(t)
	m = run(t, m, key("i"))
	m = run(t, m, key("c"))
	if len(m.log) != 0 {
		t.Fatalf("log: %+v", m.log)
	}
}

func TestImagesLoadFailureShowsReasonNotRows(t *testing.T) {
	m, fi, _ := withImages(t)
	fi.err = errors.New("compose config failed: no configuration file provided")
	m = run(t, m, key("i"))
	v := m.View()
	if !strings.Contains(v, "could not read this stack's images") || !strings.Contains(v, "no configuration file provided") {
		t.Fatalf("got:\n%s", v)
	}
}

// ---- 3.4 environment banner and explainers --------------------------------

func TestUnsetVariableBannerNamesTheVariable(t *testing.T) {
	m, fi, _ := withImages(t)
	fi.env["vylor-chat-api"] = compose.EnvProblem{Unset: []string{"GITLAB_DEPENDENCY_PROXY"}}
	m = run(t, m, key("i"))

	v := m.View()
	for _, want := range []string{"GITLAB_DEPENDENCY_PROXY", "is not set", "disabled"} {
		if !strings.Contains(v, want) {
			t.Errorf("banner missing %q:\n%s", want, v)
		}
	}
	if !strings.Contains(v, "redis") {
		t.Fatalf("the table must still be shown under the banner:\n%s", v)
	}
	golden(t, "images_env_banner", v+"\n")
}

func TestNoBannerForHealthyEnvironment(t *testing.T) {
	m, _, _ := withImages(t)
	m = run(t, m, key("i"))
	if strings.Contains(m.View(), "disabled") {
		t.Fatalf("no banner expected:\n%s", m.View())
	}
}

func TestBannerBelongsToTheSelectedStackOnly(t *testing.T) {
	m, fi, _ := withImages(t)
	fi.env["vylor-chat-api"] = compose.EnvProblem{Unset: []string{"X"}}
	m = run(t, m, key("i"))
	m = run(t, m, key("down")) // other-stack: healthy
	if strings.Contains(m.View(), "is not set") {
		t.Fatalf("banner carried over to a healthy stack:\n%s", m.View())
	}
}

func TestExplainerPerStatusShowsFixCommandForThatService(t *testing.T) {
	m, _, _ := withImages(t)
	m = run(t, m, key("i"))
	m = selectImage(t, m, "redis") // newer available
	m = run(t, m, key("?"))

	v := flatten(m.View())
	for _, want := range []string{
		"Newer available",
		"does not re-pull a tag that already exists locally",
		"pull redis",
		"up -d --no-deps redis",
		"-p vylor-chat-api",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("explainer missing %q:\n%s", want, v)
		}
	}
	if strings.ContainsAny(v, "{}") {
		t.Errorf("unfilled placeholder on screen:\n%s", v)
	}
}

func TestExplainerForUnknownNamesTheReason(t *testing.T) {
	m, _, fc := withImages(t)
	fc.answers = map[string]compose.UpstreamResult{"nginx:alpine": {Reason: compose.ReasonAuth}}
	m = run(t, m, key("i"))
	m = selectImage(t, m, "nginx")
	m = run(t, m, key("?"))
	v := flatten(m.View())
	if !strings.Contains(v, "registry needs credentials") || !strings.Contains(v, "age is the only indicator") {
		t.Fatalf("got:\n%s", v)
	}
}

func TestExplainerOffersEnvCardWhenVariableUnset(t *testing.T) {
	m, fi, _ := withImages(t)
	fi.env["vylor-chat-api"] = compose.EnvProblem{Unset: []string{"REG"}}
	m = run(t, m, key("i"))
	m = selectImage(t, m, "redis")
	m = run(t, m, key("?"))

	var titles []string
	for _, c := range m.modal.(*explainer).cards {
		titles = append(titles, c.Title)
	}
	if !strings.Contains(strings.Join(titles, "|"), "Variable not set") {
		t.Fatalf("cards: %v", titles)
	}
	env := ""
	for _, c := range m.modal.(*explainer).cards {
		if c.Title == "Variable not set" {
			env = c.Body
		}
	}
	if !strings.Contains(env, "REG") {
		t.Fatalf("variable name missing from the card: %q", env)
	}
}

func TestImagesViewFitsEverySize(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {120, 40}, {60, 20}, {40, 16}} {
		m, fi, _ := withImages(t)
		fi.env["vylor-chat-api"] = compose.EnvProblem{Unset: []string{"GITLAB_DEPENDENCY_PROXY"}}
		m = run(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		m = run(t, m, key("i"))
		lines := strings.Split(m.View(), "\n")
		if len(lines) > sz[1] {
			t.Errorf("%dx%d: %d lines overflow", sz[0], sz[1], len(lines))
		}
	}
}

// A command shown in an explainer must be pasteable: wrapped only between words,
// with a backslash continuation, never in the middle of a flag.
func TestExplainerCommandsWrapBetweenWordsAndStayPasteable(t *testing.T) {
	m, _, _ := withImages(t)
	m = run(t, m, key("i"))
	m = selectImage(t, m, "redis")
	m = run(t, m, key("?"))

	var cmd []string
	for _, l := range strings.Split(m.View(), "\n") {
		l = strings.TrimSpace(strings.Trim(strings.TrimSpace(stripANSI(l)), "│"))
		switch {
		case strings.HasPrefix(l, "docker "):
			cmd = []string{l}
		case len(cmd) > 0 && !strings.HasSuffix(cmd[len(cmd)-1], "pull redis") && l != "" && strings.HasSuffix(cmd[len(cmd)-1], `\`):
			cmd = append(cmd, l)
		}
	}
	joined := strings.ReplaceAll(strings.Join(cmd, " "), ` \ `, " ")
	if !strings.Contains(joined, "--project-directory") {
		t.Fatalf("a flag was split across lines: %q", cmd)
	}
	for _, l := range cmd[:len(cmd)-1] {
		if !strings.HasSuffix(l, `\`) {
			t.Errorf("continued line lacks a backslash: %q", l)
		}
	}
}

func TestShellWordsKeepsQuotedPathsWhole(t *testing.T) {
	got := shellWords(`docker compose -p 'my stack' -f '/a b/c.yml' pull web`)
	want := []string{"docker", "compose", "-p", "'my stack'", "-f", "'/a b/c.yml'", "pull", "web"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
}

// On a short terminal a tall card must scroll and say so, not lose its last
// lines: the fix command is at the bottom of the "newer available" card.
func TestTallExplainerScrollsAndNeverCropsSilently(t *testing.T) {
	m, _, _ := withImages(t)
	m = run(t, m, tea.WindowSizeMsg{Width: 80, Height: 16})
	m = run(t, m, key("i"))
	m = selectImage(t, m, "redis")
	m = run(t, m, key("?"))

	first := flatten(m.View())
	if !strings.Contains(first, "more line(s): down to scroll") {
		t.Fatalf("a card that does not fit must say there is more:\n%s", m.View())
	}
	if strings.Contains(first, "up -d --no-deps redis") {
		t.Fatalf("setup: the fix command should be below the fold at this height:\n%s", m.View())
	}
	if !strings.Contains(strings.Join(func() []string {
		var ks []string
		for _, h := range m.hints() {
			ks = append(ks, h.key+" "+h.label)
		}
		return ks
	}(), "|"), "scroll") {
		t.Fatalf("hints must offer scrolling: %v", m.hints())
	}
	if lines := strings.Count(m.View(), "\n") + 1; lines > 16 {
		t.Fatalf("overflow: %d lines", lines)
	}

	// Scroll one row at a time and collect everything that was ever on screen:
	// nothing in the card may be unreachable.
	seen := first
	for range 20 {
		m = run(t, m, key("down"))
		seen += " " + flatten(m.View())
	}
	for _, want := range []string{
		"Fetch it and recreate the container",
		"pull redis", "up -d --no-deps redis",
		"Restarting is not enough",
	} {
		if !strings.Contains(seen, want) {
			t.Errorf("%q was unreachable by scrolling", want)
		}
	}
	if !strings.Contains(flatten(m.View()), "(end)") {
		t.Fatalf("the bottom must be marked:\n%s", m.View())
	}
	if e := m.modal.(*explainer); e.scroll > e.rows-(e.room-1) {
		t.Fatalf("the offset must be clamped to what fits: scroll=%d rows=%d room=%d", e.scroll, e.rows, e.room)
	}
	// Overshooting must not leave the user pressing up many times to come back.
	before := m.modal.(*explainer).scroll
	m = run(t, m, key("up"))
	if got := m.modal.(*explainer); m.modal == nil || got.scroll != before-1 {
		t.Fatalf("one press up must move exactly one row after overshooting: %d -> %d", before, got.scroll)
	}
}

func TestExplainerScrollResetsWhenBrowsing(t *testing.T) {
	m, _, _ := withImages(t)
	m = run(t, m, tea.WindowSizeMsg{Width: 80, Height: 16})
	m = run(t, m, key("i"))
	m = selectImage(t, m, "redis")
	m = run(t, m, key("?"))
	for range 5 {
		m = run(t, m, key("down"))
	}
	m = run(t, m, key("right"))
	if e := m.modal.(*explainer); e.scroll != 0 {
		t.Fatalf("a new card starts at the top, scroll=%d", e.scroll)
	}
}

func TestShortCardNeedsNoScrolling(t *testing.T) {
	m, _, _ := withImages(t)
	m = run(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = run(t, m, key("?"))
	v := flatten(m.View())
	if strings.Contains(v, "down to scroll") || strings.Contains(v, "(end)") {
		t.Fatalf("a card that fits shows no scroll chrome:\n%s", m.View())
	}
	for _, h := range m.hints() {
		if h.label == "scroll" {
			t.Fatalf("no scroll hint when nothing scrolls: %v", m.hints())
		}
	}
}
