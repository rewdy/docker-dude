package ui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/runner"
)

// fakePeeker returns canned peeks and can block, so a test can watch the UI
// while a peek is in flight.
type fakePeeker struct {
	mu    sync.Mutex
	peeks map[string]compose.Peek
	errs  map[string]error
	raw   map[string]string
	block chan struct{}
	calls []string
}

func (f *fakePeeker) Peek(_ context.Context, volume string) (compose.Peek, runner.Result, error) {
	f.mu.Lock()
	f.calls = append(f.calls, volume)
	f.mu.Unlock()
	if f.block != nil {
		<-f.block
	}
	cmd := []string{"docker", "run", "--rm", "--name", "docker-dude-peek-1", "--network", "none", "-v", volume + ":/v:ro", "busybox:latest", "sh", "-c", "du"}
	res := runner.Result{Args: cmd, Duration: 140e6}
	if e := f.errs[volume]; e != nil {
		res.ExitCode, res.Err, res.Stderr = 125, errors.New("exit 125"), f.raw[volume]
		return compose.Peek{Volume: volume, Command: res.CommandLine()}, res, e
	}
	p := f.peeks[volume]
	p.Volume, p.Command = volume, res.CommandLine()
	return p, res, nil
}

func (f *fakePeeker) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func samplePeek() compose.Peek {
	return compose.Peek{
		Total: 2264 * 1024,
		Entries: []compose.PeekEntry{
			{Name: "blob", Bytes: 1956 * 1024},
			{Name: "sub", Bytes: 300 * 1024},
			{Name: "my file.txt", Bytes: 4 * 1024},
		},
	}
}

func peekHarness(t *testing.T) (Model, *fakePeeker, *fakeVolumes) {
	t.Helper()
	m, fv := volHarness(t)
	fp := &fakePeeker{
		peeks: map[string]compose.Peek{
			"vscode":    samplePeek(),
			"web_cache": samplePeek(), // in use
			"web_empty": {Empty: true, Total: 4 * 1024},
			"mystery":   samplePeek(),
		},
		errs: map[string]error{}, raw: map[string]string{},
	}
	return m.WithPeek(fp), fp, fv
}

func openPeek(t *testing.T, m Model, volume string) Model {
	t.Helper()
	m = run(t, m, key("v"))
	m = selectVolume(t, m, volume)
	return run(t, m, key("p"))
}

// ---- 3.1 the card ----------------------------------------------------------

func TestPeekShowsEntriesLargestFirstWithTotalAndCommand(t *testing.T) {
	m, fp, _ := peekHarness(t)
	m = openPeek(t, m, "vscode")

	if got := fp.called(); len(got) != 1 || got[0] != "vscode" {
		t.Fatalf("calls: %v", got)
	}
	card, ok := m.modal.(*peekCard)
	if !ok {
		t.Fatalf("modal=%T notice=%+v", m.modal, m.notice)
	}
	if card.err != nil {
		t.Fatalf("err: %+v", card.err)
	}
	v := flatten(m.View())
	for _, want := range []string{
		"Inside vscode", "read-only, nothing was changed",
		"3 entries, 2.3MB in total, largest first",
		"blob", "2MB", "sub", "307.2kB", "my file.txt", "4.1kB",
		"Command:", "docker run --rm --name docker-dude-peek-1", "--network none", "-v vscode:/v:ro",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, m.View())
		}
	}
	if i, j := strings.Index(v, "blob"), strings.Index(v, "my file.txt"); i < 0 || j < 0 || i > j {
		t.Errorf("largest must come first:\n%s", m.View())
	}
	golden(t, "peek_card", m.View()+"\n")
}

func TestPeekCommandIsLoggedAsAUserAction(t *testing.T) {
	m, _, _ := peekHarness(t)
	m = openPeek(t, m, "vscode")
	if len(m.log) != 1 || !m.log[0].OK {
		t.Fatalf("the peek command must be in the log: %+v", m.log)
	}
	for _, want := range []string{"docker run --rm", "--network none", "vscode:/v:ro"} {
		if !strings.Contains(m.log[0].Command, want) {
			t.Errorf("log %q missing %q", m.log[0].Command, want)
		}
	}
	if m.busy != 0 {
		t.Fatalf("busy leaked: %d", m.busy)
	}
}

func TestPeekEmptyVolume(t *testing.T) {
	m, _, _ := peekHarness(t)
	m = openPeek(t, m, "web_empty")
	if v := flatten(m.View()); !strings.Contains(v, "This volume is empty.") {
		t.Fatalf("got:\n%s", m.View())
	}
}

func TestPeekOnAVolumeInUseStillWorksAndSaysNothingChanged(t *testing.T) {
	m, fp, _ := peekHarness(t)
	m = openPeek(t, m, "web_cache") // in use by a container
	if len(fp.called()) != 1 {
		t.Fatalf("a read-only mount does not disturb a running container; peek must run: %v", fp.called())
	}
	if v := flatten(m.View()); !strings.Contains(v, "read-only, nothing was changed") || !strings.Contains(v, "web_cache:/v:ro") {
		t.Fatalf("got:\n%s", m.View())
	}
}

func TestPeekCardScrollsToTheLastEntryAndSaysHowManyMore(t *testing.T) {
	m, fp, _ := peekHarness(t)
	var entries []compose.PeekEntry
	for i := range 60 {
		entries = append(entries, compose.PeekEntry{Name: "entry-" + strconv.Itoa(100+i), Bytes: int64(100000 - i*1000)})
	}
	fp.peeks["vscode"] = compose.Peek{Total: 9_000_000, Entries: entries}
	m = run(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
	m = openPeek(t, m, "vscode")

	first := flatten(m.View())
	if !strings.Contains(first, "more entr") || !strings.Contains(first, "down to scroll") {
		t.Fatalf("a long listing must say there is more:\n%s", m.View())
	}
	if strings.Contains(first, "entry-159") {
		t.Fatalf("setup: the last entry should be below the fold:\n%s", m.View())
	}
	if lines := strings.Count(m.View(), "\n") + 1; lines > 24 {
		t.Fatalf("overflow: %d lines", lines)
	}
	if hints := strings.Join(hintKeys(m), " "); !strings.Contains(hints, "↑↓") {
		t.Fatalf("scrolling must be offered: %s", hints)
	}

	seen := first
	for range 80 {
		m = run(t, m, key("down"))
		seen += " " + flatten(m.View())
	}
	if !strings.Contains(seen, "entry-159") || !strings.Contains(seen, "entry-100") {
		t.Fatal("every entry must be reachable by scrolling")
	}
	if !strings.Contains(flatten(m.View()), "(end)") {
		t.Fatalf("the bottom must be marked:\n%s", m.View())
	}
	card := m.modal.(*peekCard)
	before := card.scroll
	m = run(t, m, key("up"))
	if m.modal.(*peekCard).scroll != before-1 {
		t.Fatalf("one press up after overshooting moves one row: %d -> %d", before, m.modal.(*peekCard).scroll)
	}
}

func TestPeekCardKeepsTheCommandVisibleOnShortTerminals(t *testing.T) {
	m, fp, _ := peekHarness(t)
	var entries []compose.PeekEntry
	for i := range 40 {
		entries = append(entries, compose.PeekEntry{Name: fmt.Sprintf("e%02d", i), Bytes: int64(1000 - i)})
	}
	fp.peeks["vscode"] = compose.Peek{Total: 1, Entries: entries}
	for _, h := range []int{24, 18, 16} {
		mm := run(t, m, tea.WindowSizeMsg{Width: 100, Height: h})
		mm = openPeek(t, mm, "vscode")
		if v := flatten(mm.View()); !strings.Contains(v, "Command:") || !strings.Contains(v, "vscode:/v:ro") {
			t.Errorf("height %d: the command must stay on screen:\n%s", h, mm.View())
		}
		if lines := strings.Count(mm.View(), "\n") + 1; lines > h {
			t.Errorf("height %d: %d lines overflow", h, lines)
		}
	}
}

func TestPeekCardNoHelperImage(t *testing.T) {
	m, fp, _ := peekHarness(t)
	fp.errs["vscode"] = &compose.PeekError{Kind: compose.PeekNoHelper}
	m = openPeek(t, m, "vscode")
	card := m.modal.(*peekCard)
	if card.err == nil || card.err.Kind != compose.PeekNoHelper {
		t.Fatalf("card: %+v", card)
	}
	v := flatten(m.View())
	for _, want := range []string{"busybox:latest", "alpine:latest", "never pulls", "docker pull busybox"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, m.View())
		}
	}
	if strings.Contains(v, "This volume is empty") {
		t.Fatalf("a failure must never read as an empty volume:\n%s", m.View())
	}
}

func TestPeekCardFailureShowsReasonAndRawOutput(t *testing.T) {
	m, fp, _ := peekHarness(t)
	fp.errs["vscode"] = &compose.PeekError{Kind: compose.PeekFailed, Detail: "boom"}
	fp.raw["vscode"] = "docker: Error response from daemon: boom\nline two\nline three\nline four"
	m = openPeek(t, m, "vscode")
	v := flatten(m.View())
	for _, want := range []string{"Docker could not look inside this volume. boom", "Output:", "Error response from daemon: boom"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, m.View())
		}
	}
	if strings.Contains(v, "line four") {
		t.Errorf("only the first lines of raw output are shown:\n%s", m.View())
	}
	if len(m.log) != 1 || m.log[0].OK {
		t.Fatalf("a failed peek is logged as failed: %+v", m.log)
	}
}

func TestPeekCardTimeoutAndMissingVolume(t *testing.T) {
	for kind, want := range map[compose.PeekFailure]string{
		compose.PeekTimedOut: "very large",
		compose.PeekNoVolume: "no longer exists",
	} {
		m, fp, _ := peekHarness(t)
		fp.errs["vscode"] = &compose.PeekError{Kind: kind}
		m = openPeek(t, m, "vscode")
		if !strings.Contains(flatten(m.View()), want) {
			t.Errorf("%v: missing %q:\n%s", kind, want, m.View())
		}
	}
}

func TestPeekCardClosesAndReturnsToTheListUntouched(t *testing.T) {
	m, _, _ := peekHarness(t)
	m = openPeek(t, m, "vscode")
	sel, filter := m.vols.table.sel, m.vols.table.filter
	for _, k := range []string{"esc", "q", "enter", "p"} {
		mm := m
		mm = run(t, mm, key(k))
		if mm.modal != nil {
			t.Errorf("%s should close the card", k)
		}
		if mm.vols.table.sel != sel || mm.vols.table.filter != filter || mm.mode != modeVolumes || mm.focus != paneContainers {
			t.Errorf("%s changed the view underneath", k)
		}
	}
}

// ---- 3.2 async, progress, no stray state -----------------------------------

func TestPeekRunsOffTheUIGoroutineAndShowsProgress(t *testing.T) {
	m, fp, _ := peekHarness(t)
	fp.block = make(chan struct{})
	m = run(t, m, key("v"))
	m = selectVolume(t, m, "vscode")

	nm, cmd := m.Update(key("p"))
	m = nm.(Model)
	if cmd == nil || m.busy != 1 {
		t.Fatalf("peek should start work: busy=%d", m.busy)
	}
	if v := m.View(); !strings.Contains(v, "working: looking inside vscode") {
		t.Fatalf("progress not shown:\n%s", v)
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()

	nm, _ = m.Update(key("down")) // the UI still answers while the helper runs
	m = nm.(Model)
	_ = m.View()
	select {
	case <-done:
		t.Fatal("finished before it was released")
	default:
	}
	close(fp.block)
	m = run(t, m, <-done)
	if m.busy != 0 || m.modal == nil {
		t.Fatalf("after completion: busy=%d modal=%v", m.busy, m.modal != nil)
	}
	if strings.Contains(m.View(), "working:") {
		t.Fatal("progress should clear")
	}
}

func TestPeekNeedsTheListFocusedAndASelection(t *testing.T) {
	m, fp, _ := peekHarness(t)
	m = run(t, m, key("v"))
	m = run(t, m, key("p")) // stacks pane focused
	if !strings.Contains(m.notice.text, "Press enter") || len(fp.called()) != 0 {
		t.Fatalf("notice=%q calls=%v", m.notice.text, fp.called())
	}
	m2, fp2, fv := peekHarness(t)
	fv.vols = nil
	m2 = run(t, m2, key("v"))
	m2 = run(t, m2, key("enter"))
	m2 = run(t, m2, key("p"))
	if len(fp2.called()) != 0 || !strings.Contains(m2.notice.text, "No volume") {
		t.Fatalf("notice=%q calls=%v", m2.notice.text, fp2.called())
	}
}

func TestPeekUnavailableWithoutAPeeker(t *testing.T) {
	m, _ := volHarness(t)
	m = run(t, m, key("v"))
	m = run(t, m, key("enter"))
	m = run(t, m, key("p"))
	if !strings.Contains(m.notice.text, "unavailable") || m.modal != nil {
		t.Fatalf("notice=%q", m.notice.text)
	}
}

func TestPeekPollingContinuesBehindTheCard(t *testing.T) {
	m, fp, fv := peekHarness(t)
	m = openPeek(t, m, "vscode")
	before := fv.count()
	m = run(t, m, tickMsg{})
	if fv.count() != before+1 {
		t.Fatalf("the list keeps refreshing behind the card: %d -> %d", before, fv.count())
	}
	if _, ok := m.modal.(*peekCard); !ok || len(fp.called()) != 1 {
		t.Fatal("a refresh must not close or re-run the peek")
	}
}

func TestPeekIsAllowedToRunButNeverMutates(t *testing.T) {
	m, fp, _ := peekHarness(t)
	m = openPeek(t, m, "vscode")
	for _, c := range fp.called() {
		if c != "vscode" {
			t.Fatalf("peeked at the wrong volume: %q", c)
		}
	}
	for _, e := range m.log {
		for _, bad := range []string{"volume rm", "prune", ":rw", " rm "} {
			if strings.Contains(e.Command, bad) {
				t.Fatalf("a peek must not issue %q: %s", bad, e.Command)
			}
		}
	}
}

func TestPeekCardFitsEverySize(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {120, 40}, {60, 20}, {40, 16}} {
		m, _, _ := peekHarness(t)
		m = run(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		m = openPeek(t, m, "vscode")
		if lines := strings.Count(m.View(), "\n") + 1; lines > sz[1] {
			t.Errorf("%dx%d: %d lines overflow", sz[0], sz[1], lines)
		}
	}
}
