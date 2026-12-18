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
	"github.com/rewdy/docker-dude/internal/runner"
	"github.com/rewdy/docker-dude/internal/theme"
)

// fakeClock records scheduled ticks; the test fires them explicitly.
type fakeClock struct {
	now     time.Time
	pending int
}

func (c *fakeClock) Now() time.Time { return c.now }
func (c *fakeClock) After(time.Duration, tea.Msg) tea.Cmd {
	c.pending++
	return nil // never fires on its own
}

type fakeBackend struct {
	mu         sync.Mutex
	preflight  *compose.PreflightError
	stacks     []compose.Stack
	stacksErr  error
	containers map[string][]compose.Container

	nPreflight, nStacks, nContainers int
}

func (b *fakeBackend) Preflight(context.Context) *compose.PreflightError {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nPreflight++
	return b.preflight
}

func (b *fakeBackend) Stacks(context.Context) ([]compose.Stack, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nStacks++
	return b.stacks, b.stacksErr
}

func (b *fakeBackend) Containers(_ context.Context, s compose.Stack) ([]compose.Container, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nContainers++
	return b.containers[s.Name], nil
}

func newBackend() *fakeBackend {
	return &fakeBackend{
		stacks: sampleStacks(),
		containers: map[string][]compose.Container{
			"vylor-chat-api": sampleContainers(),
			"other-stack":    {{Service: "db", Name: "o-db-1", State: "running", Image: "postgres:16"}},
		},
	}
}

// run feeds msg to the model and then executes every resulting command,
// recursively, feeding their messages back, until the model goes quiet.
func run(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	queue := []tea.Msg{msg}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 200 {
			t.Fatal("model did not settle (message loop?)")
		}
		next := queue[0]
		queue = queue[1:]
		if next == nil {
			continue
		}
		if batch, ok := next.(tea.BatchMsg); ok {
			for _, c := range batch {
				if c != nil {
					queue = append(queue, c())
				}
			}
			continue
		}
		if _, ok := next.(tea.QuitMsg); ok {
			continue
		}
		var cmd tea.Cmd
		var nm tea.Model
		nm, cmd = m.Update(next)
		m = nm.(Model)
		if cmd != nil {
			queue = append(queue, cmd())
		}
	}
	return m
}

func boot(t *testing.T, be *fakeBackend) (Model, *fakeClock) {
	t.Helper()
	plain(t)
	clk := &fakeClock{now: time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)}
	m := New(be, clk, theme.Unicode)
	m.width, m.height = 120, 40
	if cmd := m.Init(); cmd != nil {
		m = run(t, m, cmd())
	}
	return m, clk
}

func TestStartupLoadsStacksAndContainers(t *testing.T) {
	be := newBackend()
	m, clk := boot(t, be)

	if got := m.stacks.selectedName(); got != "vylor-chat-api" {
		t.Fatalf("first stack should be selected, got %q", got)
	}
	if len(m.table.rows) != len(sampleContainers()) {
		t.Fatalf("containers not loaded: %d", len(m.table.rows))
	}
	if len(m.log) != 0 {
		t.Fatalf("startup loading must not log: %v", m.log)
	}
	if clk.pending != 1 {
		t.Fatalf("refresh loop not scheduled: %d", clk.pending)
	}
}

func TestPollingRefreshesWithoutLogging(t *testing.T) {
	be := newBackend()
	m, clk := boot(t, be)
	before := be.nStacks

	be.stacks = append(be.stacks, sampleStacks()[0])
	be.stacks[len(be.stacks)-1].Name = "fresh-stack"
	m = run(t, m, tickMsg{})

	if be.nStacks != before+1 {
		t.Fatalf("tick should refresh stacks once: %d -> %d", before, be.nStacks)
	}
	if len(m.stacks.stacks) != 4 {
		t.Fatalf("new stack not picked up: %d", len(m.stacks.stacks))
	}
	if len(m.log) != 0 {
		t.Fatalf("polling must never reach the command log: %v", m.log)
	}
	if clk.pending != 2 {
		t.Fatalf("tick should reschedule itself: %d", clk.pending)
	}
}

func TestPollingPicksUpExternalStateChange(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)

	be.containers["vylor-chat-api"] = []compose.Container{
		{Service: "redis", Name: "p-redis-1", State: "exited", Image: "valkey"},
	}
	m = run(t, m, tickMsg{})

	if len(m.table.rows) != 1 || m.table.rows[0].State != "exited" {
		t.Fatalf("external change not reflected: %+v", m.table.rows)
	}
}

func TestOverlappingTicksDoNotStackPolls(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)
	before := be.nStacks

	// Tick arrives while a poll is already in flight: no second poll.
	m.polling = true
	nm, cmd := m.Update(tickMsg{})
	_ = nm
	if cmd != nil {
		// Only the reschedule batch is allowed; it must not call Stacks.
		run(t, nm.(Model), cmd())
	}
	if be.nStacks != before {
		t.Fatalf("poll started while one was in flight: %d -> %d", before, be.nStacks)
	}
}

func TestActionLogsAndRefreshesOnce(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)
	before := be.nStacks

	res := runner.Result{Args: []string{"docker", "compose", "-p", "vylor-chat-api", "restart", "redis"}, Duration: 1200 * time.Millisecond}
	m = run(t, m, ActionDoneMsg{Result: res})

	if len(m.log) != 1 {
		t.Fatalf("action must be logged exactly once: %v", m.log)
	}
	e := m.log[0]
	if e.Command != "docker compose -p vylor-chat-api restart redis" || !e.OK || e.Duration != res.Duration {
		t.Fatalf("bad entry: %+v", e)
	}
	if be.nStacks != before+1 {
		t.Fatalf("action should trigger exactly one refresh: %d -> %d", before, be.nStacks)
	}
}

func TestActionFailureIsLoggedWithError(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)
	res := runner.Result{Args: []string{"docker", "compose", "restart"}, ExitCode: 1, Stderr: "no such service\nmore", Err: errors.New("exit 1")}
	m = run(t, m, ActionDoneMsg{Result: res})

	if len(m.log) != 1 || m.log[0].OK || !strings.HasPrefix(m.log[0].Err, "no such service") {
		t.Fatalf("failure not captured: %+v", m.log)
	}
}

func TestActionDuringPollQueuesOneFollowUpRefresh(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)
	before := be.nStacks

	m.polling = true // a cycle is mid-flight when the action lands
	nm, cmd := m.Update(ActionDoneMsg{Result: runner.Result{Args: []string{"docker", "x"}}})
	m = nm.(Model)
	if cmd != nil {
		t.Fatal("must not start a second concurrent poll")
	}
	if !m.refreshAgain {
		t.Fatal("follow-up refresh not queued")
	}
	// The in-flight cycle completes; the follow-up must then run.
	m = run(t, m, stacksMsg{stacks: be.stacks})
	if be.nStacks != before+1 {
		t.Fatalf("follow-up refresh did not run: %d -> %d", before, be.nStacks)
	}
	if m.refreshAgain {
		t.Fatal("refreshAgain should be consumed")
	}
}

func TestSelectionChangeLoadsThatStacksContainers(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)

	m = run(t, m, tea.KeyMsg{Type: tea.KeyDown})

	if got := m.stacks.selectedName(); got != "other-stack" {
		t.Fatalf("got %q", got)
	}
	if len(m.table.rows) != 1 || m.table.rows[0].Service != "db" {
		t.Fatalf("containers for new stack not shown: %+v", m.table.rows)
	}
}

func TestStaleContainersForOldSelectionAreIgnored(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)
	m = run(t, m, tea.KeyMsg{Type: tea.KeyDown}) // now other-stack

	// A slow response for the previously selected stack arrives late.
	m = run(t, m, containersMsg{stack: "vylor-chat-api", rows: sampleContainers()})

	if len(m.table.rows) != 1 || m.table.rows[0].Service != "db" {
		t.Fatalf("late response clobbered the table: %+v", m.table.rows)
	}
}

func TestNoStacksShowsEmptyState(t *testing.T) {
	be := newBackend()
	be.stacks = nil
	m, _ := boot(t, be)

	if !strings.Contains(m.View(), "no stacks running") {
		t.Fatalf("empty state missing:\n%s", m.View())
	}
	if len(m.table.rows) != 0 {
		t.Fatal("table should be empty")
	}
}

func TestPreflightErrorScreen(t *testing.T) {
	be := newBackend()
	be.preflight = &compose.PreflightError{
		Title: "Docker is not running",
		Help:  "Start Docker Desktop (or the docker daemon), then press r to retry.",
	}
	m, _ := boot(t, be)

	v := m.View()
	for _, want := range []string{"Docker is not running", "Start Docker Desktop", "r retry", "q quit"} {
		if !strings.Contains(v, want) {
			t.Errorf("error screen missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "STACKS") {
		t.Errorf("normal UI must not render behind the error:\n%s", v)
	}
	if be.nStacks != 0 {
		t.Fatalf("must not list stacks while Docker is unusable: %d", be.nStacks)
	}
	golden(t, "preflight_error", v+"\n")
}

func TestPreflightRetryRecovers(t *testing.T) {
	be := newBackend()
	be.preflight = &compose.PreflightError{Title: "Docker is not running", Help: "start it"}
	m, _ := boot(t, be)

	be.preflight = nil // user starts Docker
	m = run(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})

	if m.preflight != nil {
		t.Fatalf("still showing error: %+v", m.preflight)
	}
	if len(m.stacks.stacks) != 3 {
		t.Fatalf("stacks not loaded after recovery: %d", len(m.stacks.stacks))
	}
}

func TestPreflightAutoRecoversOnTick(t *testing.T) {
	be := newBackend()
	be.preflight = &compose.PreflightError{Title: "Docker is not running", Help: "start it"}
	m, _ := boot(t, be)

	be.preflight = nil
	m = run(t, m, tickMsg{})

	if m.preflight != nil || len(m.stacks.stacks) != 3 {
		t.Fatalf("did not auto-recover: preflight=%v stacks=%d", m.preflight, len(m.stacks.stacks))
	}
}

func TestDockerDyingMidSessionShowsErrorScreen(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)

	be.stacksErr = errors.New("cannot connect")
	be.preflight = &compose.PreflightError{Title: "Docker is not running", Help: "start it"}
	m = run(t, m, tickMsg{})

	if m.preflight == nil || !strings.Contains(m.View(), "Docker is not running") {
		t.Fatalf("should surface the outage:\n%s", m.View())
	}
}

func TestListingErrorWithHealthyDockerDoesNotLoop(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)

	be.stacksErr = errors.New("some compose failure")
	// run() fails the test if the model never settles.
	m = run(t, m, tickMsg{})

	if m.preflight != nil {
		t.Fatal("docker is healthy; no error screen expected")
	}
	if m.loadErr == "" {
		t.Fatal("listing error should be recorded")
	}
	if m.polling {
		t.Fatal("poll flag stuck after failure")
	}
}

func TestQuitKeys(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)
	for _, k := range []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune{'q'}},
		{Type: tea.KeyCtrlC},
	} {
		_, cmd := m.Update(k)
		if cmd == nil {
			t.Fatalf("%v: expected quit", k)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("%v: expected QuitMsg", k)
		}
	}
	// q must also quit from the error screen.
	be.preflight = &compose.PreflightError{Title: "x", Help: "y"}
	em, _ := boot(t, be)
	if _, cmd := em.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}); cmd == nil {
		t.Fatal("q should quit on the error screen")
	}
}

func TestTabSwitchesPaneAndNavigationFollowsFocus(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)

	m = run(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if m.focus != paneContainers {
		t.Fatal("tab should focus containers")
	}
	m = run(t, m, tea.KeyMsg{Type: tea.KeyDown})
	if m.stacks.selectedName() != "vylor-chat-api" {
		t.Fatal("down in containers pane must not change the stack")
	}
	if c, _ := m.table.selected(); c.Service != "nginx" {
		t.Fatalf("container selection did not move: %q", c.Service)
	}
}

func TestViewFitsTerminal(t *testing.T) {
	be := newBackend()
	for _, sz := range [][2]int{{80, 24}, {120, 40}, {40, 20}} {
		m, _ := boot(t, be)
		m = run(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		lines := strings.Split(m.View(), "\n")
		if len(lines) > sz[1] {
			t.Errorf("%dx%d: %d lines overflow the screen", sz[0], sz[1], len(lines))
		}
		for i, l := range lines {
			if w := len([]rune(stripANSI(l))); w > sz[0] {
				t.Errorf("%dx%d: line %d is %d wide", sz[0], sz[1], i, w)
			}
		}
	}
}

func stripANSI(s string) string { return ansiRE.ReplaceAllString(s, "") }

func TestEnterStepsIntoContainersAndEscStepsBack(t *testing.T) {
	m, _ := boot(t, newBackend())
	if m.focus != paneStacks {
		t.Fatal("the app starts on the stacks")
	}
	m = run(t, m, key("enter"))
	if m.focus != paneContainers {
		t.Fatal("enter on a stack moves into its containers")
	}
	m = run(t, m, key("down"))
	if c, _ := m.table.selected(); c.Service != "nginx" {
		t.Fatalf("navigation now moves containers: %q", c.Service)
	}
	m = run(t, m, key("enter"))
	if m.focus != paneContainers {
		t.Fatal("enter inside the list must not leave it")
	}
	m = run(t, m, key("esc"))
	if m.focus != paneStacks {
		t.Fatal("esc goes back to the stacks")
	}
	if c, _ := m.table.selected(); c.Service != "nginx" {
		t.Fatalf("stepping out keeps the container selection: %q", c.Service)
	}
	m = run(t, m, key("esc"))
	if m.focus != paneStacks || m.modal != nil {
		t.Fatal("esc on the stacks is harmless")
	}
}

func TestEnterWithNoStackDoesNothing(t *testing.T) {
	be := newBackend()
	be.stacks = nil
	m, _ := boot(t, be)
	m = run(t, m, key("enter"))
	if m.focus != paneStacks {
		t.Fatal("there is nothing to step into")
	}
}

func TestTabStillTogglesPanes(t *testing.T) {
	m, _ := boot(t, newBackend())
	m = run(t, m, key("tab"))
	if m.focus != paneContainers {
		t.Fatal("tab still works")
	}
	m = run(t, m, key("tab"))
	if m.focus != paneStacks {
		t.Fatal("tab toggles back")
	}
}

func TestEscStillClosesAnOverlayInsteadOfChangingFocus(t *testing.T) {
	m, _ := boot(t, newBackend())
	m = run(t, m, key("enter"))
	m = run(t, m, key("?"))
	m = run(t, m, key("esc"))
	if m.modal != nil {
		t.Fatal("esc closes the explainer")
	}
	if m.focus != paneContainers {
		t.Fatal("closing an overlay must not also step out of the list")
	}
}

func TestEnterAndEscWorkInTheImagesView(t *testing.T) {
	m, _, _ := withImages(t)
	m = run(t, m, key("i"))
	m = run(t, m, key("enter"))
	if m.focus != paneContainers || m.mode != modeImages {
		t.Fatalf("focus=%v mode=%v", m.focus, m.mode)
	}
	m = run(t, m, key("down"))
	if m.images.sel != 1 {
		t.Fatalf("the images table is what moves: %d", m.images.sel)
	}
	m = run(t, m, key("esc"))
	if m.focus != paneStacks || m.mode != modeImages {
		t.Fatal("esc steps back without leaving the images view")
	}
}

func TestHintsAdvertiseEnterAndEsc(t *testing.T) {
	m, _ := boot(t, newBackend())
	if got := strings.Join(hintKeys(m), " "); !strings.Contains(" "+got+" ", " enter ") || strings.Contains(" "+got+" ", " tab ") {
		t.Fatalf("stacks pane hints: %s", got)
	}
	m = run(t, m, key("enter"))
	if got := strings.Join(hintKeys(m), " "); !strings.Contains(" "+got+" ", " esc ") {
		t.Fatalf("list hints: %s", got)
	}
}
