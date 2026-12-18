package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/runner"
	"github.com/rewdy/docker-dude/internal/theme"
)

func okResult(args ...string) runner.Result {
	return runner.Result{Args: append([]string{"docker"}, args...), Duration: 1200 * time.Millisecond}
}

func failResult(stderr string, args ...string) runner.Result {
	return runner.Result{
		Args: append([]string{"docker"}, args...), ExitCode: 1, Stderr: stderr,
		Err: errors.New("exit status 1"), Duration: 80 * time.Millisecond,
	}
}

func key(s string) tea.KeyMsg {
	switch s {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// ---- 5.1 command log ------------------------------------------------------

func TestLogShowsCommandStatusAndDuration(t *testing.T) {
	plain(t)
	entries := []LogEntry{
		entryFrom(okResult("compose", "-p", "p", "restart", "redis"), time.Time{}),
		entryFrom(failResult("no such service: nope\nusage: ...", "compose", "-p", "p", "restart", "nope"), time.Time{}),
	}
	out := logView(entries, 80, 6, theme.Unicode)
	golden(t, "log_two_entries", out+"\n")

	for _, want := range []string{
		"$ docker compose -p p restart redis", "ok 1.2s",
		"$ docker compose -p p restart nope", "FAILED 80ms",
		"! no such service: nope",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "usage:") {
		t.Errorf("only the first error line belongs in the pane:\n%s", out)
	}
}

func TestLogOrderingKeepsNewestVisible(t *testing.T) {
	plain(t)
	var entries []LogEntry
	for _, svc := range []string{"a", "b", "c", "d", "e"} {
		entries = append(entries, entryFrom(okResult("compose", "restart", svc), time.Time{}))
	}
	out := logView(entries, 60, 3, theme.Unicode)
	lines := strings.Split(out, "\n")
	if len(lines) != 3 {
		t.Fatalf("height %d, want 3", len(lines))
	}
	if !strings.Contains(lines[0], "restart c") || !strings.Contains(lines[2], "restart e") {
		t.Fatalf("expected oldest-first, newest last (c..e):\n%s", out)
	}
	if strings.Contains(out, "restart a") {
		t.Fatalf("scrolled-off entry still shown:\n%s", out)
	}
}

func TestLogFailureStyledRedAndSuccessGreen(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(old)

	ok := entryLines(entryFrom(okResult("x"), time.Time{}), 60)
	bad := entryLines(entryFrom(failResult("boom", "x"), time.Time{}), 60)

	green := "\x1b[38;2;52;211;153m" // #34D399
	red := "\x1b[38;2;248;113;113m"  // #F87171
	if !strings.Contains(ok[0], green) || strings.Contains(ok[0], red) {
		t.Errorf("success should be green only: %q", ok[0])
	}
	if !strings.Contains(strings.Join(bad, "\n"), red) {
		t.Errorf("failure should be red: %q", bad)
	}
}

func TestLogLongCommandWrapsAndStaysPasteable(t *testing.T) {
	plain(t)
	res := okResult("compose", "-p", "my stack", "-f", "/a/very/long/path/docker-compose.yml",
		"-f", "/another/long/path/docker-compose.override.yml", "restart", "web")
	e := entryFrom(res, time.Time{})
	lines := entryLines(e, 50)

	if len(lines) < 2 {
		t.Fatalf("expected wrapping at width 50:\n%s", strings.Join(lines, "\n"))
	}
	// Reassemble: strip the "$ "/indent prefix and status, join continuation lines.
	var rebuilt []string
	for i, l := range lines {
		l = strings.TrimRight(l, " ")
		if i == 0 {
			l = strings.TrimPrefix(l, "$ ")
			l = strings.TrimSuffix(l, " ok 1.2s")
			l = strings.TrimRight(l, " ")
		} else {
			l = strings.TrimPrefix(l, "  ")
		}
		rebuilt = append(rebuilt, l)
	}
	joined := strings.ReplaceAll(strings.Join(rebuilt, "\n"), " \\\n", " ")
	if joined != e.Command {
		t.Fatalf("wrapped log does not reassemble to the command\n got: %q\nwant: %q", joined, e.Command)
	}
	for i, l := range lines {
		if w := lipgloss.Width(l); w > 50 {
			t.Errorf("line %d is %d wide: %q", i, w, l)
		}
	}
}

func TestWrapPartsNeverSplitsWords(t *testing.T) {
	parts := []string{"docker", "compose", "-p", "'my stack'", "restart"}
	for _, w := range []int{10, 16, 24, 80} {
		lines := wrapParts(parts, w, w)
		var rebuilt []string
		for _, l := range lines {
			rebuilt = append(rebuilt, strings.TrimSuffix(l, " \\"))
		}
		got := strings.Join(rebuilt, " ")
		if got != strings.Join(parts, " ") {
			t.Errorf("width %d: %q", w, got)
		}
		for i, l := range lines[:len(lines)-1] {
			if !strings.HasSuffix(l, ` \`) {
				t.Errorf("width %d line %d lacks continuation: %q", w, i, l)
			}
		}
		if strings.HasSuffix(lines[len(lines)-1], `\`) {
			t.Errorf("width %d: last line must not continue", w)
		}
	}
}

func TestLogEmptyState(t *testing.T) {
	plain(t)
	out := logView(nil, 70, 3, theme.Unicode)
	if !strings.Contains(out, "no commands run yet") {
		t.Fatalf("empty state missing:\n%s", out)
	}
}

func TestFmtDur(t *testing.T) {
	cases := map[time.Duration]string{
		0: "0ms", 80 * time.Millisecond: "80ms", 1200 * time.Millisecond: "1.2s",
		59 * time.Second: "59.0s", 65 * time.Second: "1m5s",
	}
	for d, want := range cases {
		if got := fmtDur(d); got != want {
			t.Errorf("fmtDur(%v)=%q want %q", d, got, want)
		}
	}
}

func TestModelLogShowsPastActions(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)
	m = run(t, m, ActionDoneMsg{Result: okResult("compose", "-p", "vylor-chat-api", "restart", "redis")})
	v := m.View()
	if !strings.Contains(v, "$ docker compose -p vylor-chat-api restart redis") {
		t.Fatalf("log not rendered in the main view:\n%s", v)
	}
}

// ---- 5.2 key hints --------------------------------------------------------

func hintKeys(m Model) []string {
	var ks []string
	for _, h := range m.hints() {
		ks = append(ks, h.key)
	}
	return ks
}

func TestHintsChangeWithFocus(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)

	stacks := m.hints()
	m = run(t, m, key("tab"))
	containers := m.hints()

	if stacks[0].label == containers[0].label {
		t.Fatalf("hints should differ by pane: %v vs %v", stacks, containers)
	}
	if !strings.Contains(stacks[0].label, "stack") || !strings.Contains(containers[0].label, "container") {
		t.Fatalf("unhelpful labels: %v / %v", stacks, containers)
	}
}

func TestHintsWhileModalOpenAreModalKeys(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)
	m = run(t, m, key("?"))

	got := strings.Join(hintKeys(m), " ")
	if !strings.Contains(got, "esc") {
		t.Fatalf("modal hints should offer close: %v", got)
	}
	if strings.Contains(got, "quit") || strings.Contains(got, "tab") {
		t.Fatalf("background keys leaked into modal hints: %v", got)
	}
}

func TestHintsOnErrorScreen(t *testing.T) {
	be := newBackend()
	be.preflight = &compose.PreflightError{Title: "x", Help: "y"}
	m, _ := boot(t, be)
	got := strings.Join(hintKeys(m), " ")
	if got != "r q" {
		t.Fatalf("got %q", got)
	}
}

func TestHintBarDropsWhatDoesNotFit(t *testing.T) {
	plain(t)
	hs := []hint{{"↑↓", "select stack"}, {"tab", "containers"}, {"?", "explain"}, {"q", "quit"}}
	for _, w := range []int{80, 30, 15, 5} {
		out := hintBar(hs, w)
		if lipgloss.Width(out) > w {
			t.Errorf("width %d: bar is %d wide: %q", w, lipgloss.Width(out), out)
		}
	}
	// Help and quit are pinned: they survive however narrow the bar gets.
	for _, w := range []int{80, 30, 20, 17} {
		out := hintBar(hs, w)
		if !strings.Contains(out, "? explain") || !strings.Contains(out, "q quit") {
			t.Errorf("width %d: help/quit dropped: %q", w, out)
		}
	}
	// Other hints go from the end first, keeping the leading ones.
	if got := hintBar(hs, 40); !strings.Contains(got, "select stack") || strings.Contains(got, "containers") {
		t.Errorf("expected leading hint kept and trailing dropped at 40: %q", got)
	}
	// "↑↓" is two columns wide, not six bytes.
	if got := hintBar([]hint{{"↑↓", "move"}}, 7); !strings.Contains(got, "move") {
		t.Errorf("multibyte key mis-measured: %q", got)
	}
	if hintBar(nil, 40) != "" {
		t.Error("no hints should render nothing")
	}
}

// ---- 5.4 explain overlay --------------------------------------------------

func TestExplainOpensToggleAndCloses(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)

	m = run(t, m, key("?"))
	if m.modal == nil {
		t.Fatal("? should open the overlay")
	}
	m = run(t, m, key("?"))
	if m.modal != nil {
		t.Fatal("? again should close it")
	}

	m = run(t, m, key("?"))
	m = run(t, m, key("esc"))
	if m.modal != nil {
		t.Fatal("esc should close it")
	}
}

func TestExplainRestoresFocusAndSelection(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)
	m = run(t, m, key("tab"))
	m = run(t, m, key("down"))
	focus, sel := m.focus, m.table.sel

	m = run(t, m, key("?"))
	m = run(t, m, key("down")) // must not leak through to the table
	m = run(t, m, key("esc"))

	if m.focus != focus || m.table.sel != sel {
		t.Fatalf("focus/selection changed across overlay: focus %v->%v sel %d->%d", focus, m.focus, sel, m.table.sel)
	}
}

func TestExplainOwnsKeyboardSoQClosesInsteadOfQuitting(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)
	m = run(t, m, key("?"))

	nm, cmd := m.Update(key("q"))
	m = nm.(Model)
	if m.modal != nil {
		t.Fatal("q should close the overlay")
	}
	if cmd != nil {
		if _, quit := cmd().(tea.QuitMsg); quit {
			t.Fatal("q must not quit while the overlay is open")
		}
	}
	// ctrl+c is the escape hatch and always quits.
	m = run(t, m, key("?"))
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c should quit even with an overlay open")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("ctrl+c should produce QuitMsg")
	}
}

func TestExplainIsContextual(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)

	m = run(t, m, key("?"))
	if got := m.modal.(*explainer).cards[0].Title; got != "Stacks" {
		t.Fatalf("stacks pane should lead with Stacks, got %q", got)
	}
	m = run(t, m, key("esc"))

	// Select the paused swagger-ui container: its state leads.
	m = run(t, m, key("tab"))
	m = run(t, m, key("down"))
	m = run(t, m, key("down"))
	m = run(t, m, key("?"))
	if got := m.modal.(*explainer).cards[0].Title; got != "Paused" {
		t.Fatalf("paused container should lead with Paused, got %q", got)
	}
}

func TestExplainOneOffContainerGetsRunCard(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)
	m = run(t, m, key("tab"))
	for range 3 { // the [run] container is the last row
		m = run(t, m, key("down"))
	}
	m = run(t, m, key("?"))

	var titles []string
	for _, c := range m.modal.(*explainer).cards {
		titles = append(titles, c.Title)
	}
	if !strings.Contains(strings.Join(titles, ","), "One-off container") {
		t.Fatalf("one-off card missing: %v", titles)
	}
}

func TestExplainBrowseWrapsAround(t *testing.T) {
	e := newExplainer("pane:stacks", "pane:containers", "pane:log")
	var mo modal = e
	mo, _ = mo.update(key("left"))
	if e.idx != 2 {
		t.Fatalf("left from 0 should wrap to last, got %d", e.idx)
	}
	mo, _ = mo.update(key("right"))
	if e.idx != 0 {
		t.Fatalf("right from last should wrap to 0, got %d", e.idx)
	}
	if mo == nil {
		t.Fatal("browsing must not close the overlay")
	}
}

func TestExplainSkipsUnknownKeysAndHandlesEmpty(t *testing.T) {
	e := newExplainer("nope:nothing", "pane:log")
	if len(e.cards) != 1 {
		t.Fatalf("unknown key should be skipped: %d cards", len(e.cards))
	}
	empty := newExplainer("nope")
	if empty.view(80, 10, theme.Unicode) != "" {
		t.Fatal("no cards should render nothing")
	}
	mo, _ := empty.update(key("right")) // must not panic or divide by zero
	if mo == nil {
		t.Fatal("overlay should stay open until dismissed")
	}
}

func TestExplainOverlayRendersOverBody(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be)
	m = run(t, m, key("?"))
	v := m.View()

	if !strings.Contains(v, "A stack is one docker compose project") {
		t.Fatalf("explanation text not shown:\n%s", v)
	}
	if !strings.Contains(v, "LOG") || !strings.Contains(v, "close") {
		t.Fatalf("log title and hint bar should stay visible:\n%s", v)
	}
	if lines := strings.Count(v, "\n") + 1; lines > m.height {
		t.Fatalf("overlay pushed the screen past the terminal: %d > %d", lines, m.height)
	}
	golden(t, "explain_overlay", v+"\n")
}
