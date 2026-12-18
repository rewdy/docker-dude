package ui

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/runner"
)

// fakeActions records every call and returns canned results. When block is
// set, calls wait on it so tests can observe the UI mid-action.
type fakeActions struct {
	mu    sync.Mutex
	calls []string

	block chan struct{}

	stepResults map[string]runner.Result // keyed "kind service", e.g. "pull cache"

	restart, pause, unpause, down, shell runner.Result
	preview                              compose.Preview
	previewRes                           runner.Result
}

func (f *fakeActions) rec(s string) {
	f.mu.Lock()
	f.calls = append(f.calls, s)
	f.mu.Unlock()
	if f.block != nil {
		<-f.block
	}
}

func (f *fakeActions) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func res(args ...string) runner.Result {
	return runner.Result{Args: append([]string{"docker"}, args...), Duration: 50 * time.Millisecond}
}

func (f *fakeActions) Restart(_ context.Context, t compose.Target) runner.Result {
	f.rec("restart " + t.Stack + "/" + t.Service)
	if f.restart.Args != nil {
		return f.restart
	}
	return res("compose", "-p", t.Stack, "restart", t.Service)
}
func (f *fakeActions) Pause(_ context.Context, t compose.Target) runner.Result {
	f.rec("pause " + t.Stack + "/" + t.Service)
	return res("compose", "-p", t.Stack, "pause", t.Service)
}
func (f *fakeActions) Unpause(_ context.Context, t compose.Target) runner.Result {
	f.rec("unpause " + t.Stack + "/" + t.Service)
	return res("compose", "-p", t.Stack, "unpause", t.Service)
}
func (f *fakeActions) DownPreview(_ context.Context, stack string, v bool) (compose.Preview, runner.Result) {
	f.rec("preview " + stack + volTag(v))
	p := f.preview
	p.WithVolumes = v
	r := f.previewRes
	if r.Args == nil {
		r = res("compose", "-p", stack, "down", "--dry-run")
	}
	return p, r
}
func (f *fakeActions) Down(_ context.Context, stack string, v bool) runner.Result {
	f.rec("down " + stack + volTag(v))
	if f.down.Args != nil {
		return f.down
	}
	return res("compose", "-p", stack, "down")
}
func (f *fakeActions) ShellCheck(_ context.Context, t compose.Target) runner.Result {
	f.rec("shellcheck " + t.Stack + "/" + t.Service)
	if f.shell.Args != nil {
		return f.shell
	}
	return res("compose", "-p", t.Stack, "exec", "-T", t.Service, "sh")
}
func (f *fakeActions) ShellCommand(t compose.Target) *exec.Cmd {
	return exec.Command("true")
}

// flatten removes box borders and collapses whitespace so assertions do not
// depend on where text wraps.
func flatten(s string) string {
	s = strings.NewReplacer("│", " ", "╭", " ", "╮", " ", "╰", " ", "╯", " ", "─", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func (f *fakeActions) RunStep(_ context.Context, st compose.Step) runner.Result {
	key := st.Kind.String() + " " + st.Service
	f.rec("step " + key)
	r, ok := f.stepResults[key]
	if !ok {
		r = runner.Result{Duration: 20 * time.Millisecond}
	}
	r.Args = append([]string{"docker"}, st.Args...)
	return r
}

func volTag(v bool) string {
	if v {
		return "+volumes"
	}
	return ""
}

func withActions(t *testing.T) (Model, *fakeActions, *fakeBackend) {
	t.Helper()
	be := newBackend()
	m, _ := boot(t, be)
	fa := &fakeActions{}
	fa.preview = compose.Preview{
		Remove:  []compose.Item{{Kind: "Container", Name: "p-redis-1"}, {Kind: "Container", Name: "p-nginx-1"}},
		Kept:    []compose.Item{{Kind: "Network", Name: "shared"}},
		Reasons: map[compose.Item]string{{Kind: "Network", Name: "shared"}: "still in use by something outside this stack"},
	}
	return m.WithActions(fa), fa, be
}

// ---- 6.1 restart / pause --------------------------------------------------

func TestRestartContainerAndStack(t *testing.T) {
	m, fa, _ := withActions(t)

	// Stacks pane focused: whole stack.
	m = run(t, m, key("r"))
	// Containers pane: just the selected service.
	m = run(t, m, key("tab"))
	m = run(t, m, key("r"))

	want := []string{"restart vylor-chat-api/", "restart vylor-chat-api/redis"}
	if got := fa.called(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("calls=%v want %v", got, want)
	}
	if len(m.log) != 2 || !m.log[0].OK {
		t.Fatalf("results must reach the log: %+v", m.log)
	}
	if m.busy != 0 {
		t.Fatalf("busy counter leaked: %d", m.busy)
	}
}

func TestPauseTogglesByState(t *testing.T) {
	m, fa, _ := withActions(t)
	m = run(t, m, key("tab"))

	m = run(t, m, key("p")) // redis is running -> pause
	m = run(t, m, key("down"))
	m = run(t, m, key("down")) // swagger-ui is paused -> unpause
	m = run(t, m, key("p"))

	want := "pause vylor-chat-api/redis|unpause vylor-chat-api/swagger-ui"
	if got := strings.Join(fa.called(), "|"); got != want {
		t.Fatalf("calls=%s want %s", got, want)
	}
}

func TestPauseStackPausesWhenAnythingRunning(t *testing.T) {
	m, fa, _ := withActions(t) // sample stack mixes running and paused
	m = run(t, m, key("p"))
	if got := strings.Join(fa.called(), "|"); got != "pause vylor-chat-api/" {
		t.Fatalf("got %s", got)
	}
}

func TestPauseRefusesStoppedContainer(t *testing.T) {
	m, fa, be := withActions(t)
	be.containers["vylor-chat-api"] = []compose.Container{{Service: "job", Name: "p-job-1", State: "exited"}}
	m = run(t, m, tickMsg{})
	m = run(t, m, key("tab"))
	m = run(t, m, key("p"))

	if len(fa.called()) != 0 {
		t.Fatalf("must not run pause on an exited container: %v", fa.called())
	}
	if !strings.Contains(m.notice.text, "running or paused") {
		t.Fatalf("expected guidance, got %q", m.notice.text)
	}
}

func TestUIStaysResponsiveWhileActionRuns(t *testing.T) {
	m, fa, _ := withActions(t)
	fa.block = make(chan struct{})

	nm, cmd := m.Update(key("r"))
	m = nm.(Model)
	if cmd == nil || m.busy != 1 {
		t.Fatalf("restart should start work: busy=%d", m.busy)
	}
	if !strings.Contains(m.View(), "working: restarting vylor-chat-api") {
		t.Fatalf("progress not shown:\n%s", m.View())
	}

	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }() // runs off the UI goroutine, as Bubble Tea does

	// While the command is blocked, the model still handles input and renders.
	nm, _ = m.Update(key("tab"))
	m = nm.(Model)
	if m.focus != paneContainers {
		t.Fatal("input ignored while an action runs")
	}
	_ = m.View()

	select {
	case <-done:
		t.Fatal("action finished before it was released")
	case <-time.After(30 * time.Millisecond):
	}

	close(fa.block)
	msg := <-done
	m = run(t, m, msg)
	if m.busy != 0 || len(m.log) != 1 {
		t.Fatalf("after completion: busy=%d log=%d", m.busy, len(m.log))
	}
	if strings.Contains(m.View(), "working:") {
		t.Fatal("progress indicator should clear")
	}
}

func TestActionsRefreshDataOnce(t *testing.T) {
	m, _, be := withActions(t)
	before := be.nStacks
	m = run(t, m, key("r"))
	if be.nStacks != before+1 {
		t.Fatalf("expected one refresh after the action: %d -> %d", before, be.nStacks)
	}
	_ = m
}

func TestOneOffContainerRejectsServiceActions(t *testing.T) {
	m, fa, _ := withActions(t)
	m = run(t, m, key("tab"))
	for range 3 {
		m = run(t, m, key("down"))
	} // the [run] container
	for _, k := range []string{"r", "p", "s"} {
		m = run(t, m, key(k))
		if !strings.Contains(m.notice.text, "one-off") {
			t.Fatalf("%s: expected one-off explanation, got %q", k, m.notice.text)
		}
	}
	if len(fa.called()) != 0 {
		t.Fatalf("nothing should run for a one-off container: %v", fa.called())
	}
}

func TestNoStackSelectedGivesGuidanceNotCrash(t *testing.T) {
	be := newBackend()
	be.stacks = nil
	m, _ := boot(t, be)
	fa := &fakeActions{}
	m = m.WithActions(fa)
	for _, k := range []string{"r", "p", "d", "D", "s"} {
		m = run(t, m, key(k))
		if m.notice.text == "" {
			t.Fatalf("%s: expected guidance", k)
		}
	}
	if len(fa.called()) != 0 {
		t.Fatalf("calls=%v", fa.called())
	}
}

// ---- 6.2 down flow --------------------------------------------------------

func TestDownShowsDryRunPreviewBeforeAnything_Destructive(t *testing.T) {
	m, fa, _ := withActions(t)
	m = run(t, m, key("d"))

	if got := strings.Join(fa.called(), "|"); got != "preview vylor-chat-api" {
		t.Fatalf("only the dry run may happen before confirmation: %s", got)
	}
	if m.modal == nil {
		t.Fatal("confirmation should be open")
	}
	v := m.View()
	for _, want := range []string{
		"Down vylor-chat-api?", "Container p-redis-1", "Container p-nginx-1",
		"Left alone", "Network shared", "still in use", "Volumes are kept", "y confirm",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("preview missing %q:\n%s", want, v)
		}
	}
	golden(t, "down_preview", v+"\n")
}

func TestDownConfirmRunsDownAndLogsIt(t *testing.T) {
	m, fa, _ := withActions(t)
	m = run(t, m, key("d"))
	m = run(t, m, key("y"))

	if got := strings.Join(fa.called(), "|"); got != "preview vylor-chat-api|down vylor-chat-api" {
		t.Fatalf("calls=%s", got)
	}
	if m.modal != nil {
		t.Fatal("modal should close")
	}
	var cmds []string
	for _, e := range m.log {
		cmds = append(cmds, e.Command)
	}
	if len(cmds) != 2 || !strings.Contains(cmds[0], "--dry-run") || strings.Contains(cmds[1], "--dry-run") {
		t.Fatalf("log should show the dry run then the real down: %v", cmds)
	}
}

func TestDownCancelChangesNothing(t *testing.T) {
	for _, cancel := range []string{"n", "esc"} {
		m, fa, _ := withActions(t)
		m = run(t, m, key("d"))
		m = run(t, m, key(cancel))
		if m.modal != nil {
			t.Fatalf("%s: modal still open", cancel)
		}
		if got := strings.Join(fa.called(), "|"); got != "preview vylor-chat-api" {
			t.Fatalf("%s: cancel must not run down: %s", cancel, got)
		}
	}
}

func TestDownIgnoresStrayKeysInPrompt(t *testing.T) {
	m, fa, _ := withActions(t)
	m = run(t, m, key("d"))
	for _, k := range []string{"x", "enter", "r", "q", "tab"} {
		m = run(t, m, key(k))
	}
	if m.modal == nil {
		t.Fatal("stray keys must not dismiss or confirm")
	}
	for _, c := range fa.called() {
		if strings.HasPrefix(c, "down ") || strings.HasPrefix(c, "restart") {
			t.Fatalf("stray key triggered %q", c)
		}
	}
}

func TestDownPreviewFailureShowsErrorAndNoModal(t *testing.T) {
	m, fa, _ := withActions(t)
	fa.previewRes = runner.Result{Args: []string{"docker", "compose", "down", "--dry-run"}, ExitCode: 1, Err: errors.New("x"), Stderr: "no configuration file provided"}
	m = run(t, m, key("d"))

	if m.modal != nil {
		t.Fatal("no confirmation without a valid preview")
	}
	if !m.notice.isErr || !strings.Contains(m.notice.text, "compose file") {
		t.Fatalf("notice=%+v", m.notice)
	}
	if len(m.log) != 1 || m.log[0].OK {
		t.Fatalf("failed preview should be logged: %+v", m.log)
	}
}

func TestDownWithNothingToRemoveSaysSo(t *testing.T) {
	m, fa, _ := withActions(t)
	fa.preview = compose.Preview{}
	m = run(t, m, key("d"))
	if !strings.Contains(m.View(), "Nothing to remove") {
		t.Fatalf("empty preview should say so:\n%s", m.View())
	}
}

func TestDownPreviewPagesLongLists(t *testing.T) {
	m, fa, _ := withActions(t)
	fa.preview = compose.Preview{}
	for i := range 12 {
		fa.preview.Remove = append(fa.preview.Remove, compose.Item{Kind: "Container", Name: "c" + string(rune('a'+i))})
	}
	m = run(t, m, tea.WindowSizeMsg{Width: 80, Height: 16})
	m = run(t, m, key("d"))
	if !strings.Contains(flatten(m.View()), "more: down to scroll") {
		t.Fatalf("expected a paging marker:\n%s", m.View())
	}
	for range 12 {
		m = run(t, m, key("down"))
	}
	if !strings.Contains(flatten(m.View()), "Container cl") {
		t.Fatalf("the last target cannot be reached:\n%s", m.View())
	}
}

// ---- 6.3 typed confirmation -----------------------------------------------

func typeText(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		m = run(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return m
}

func TestDownVolumesRequiresExactStackName(t *testing.T) {
	m, fa, _ := withActions(t)
	m = run(t, m, key("D"))

	v := flatten(m.View()) // the warning wraps inside the box
	for _, want := range []string{"AND DELETE its volumes", "cannot be undone", `Type "vylor-chat-api"`} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	if got := strings.Join(fa.called(), "|"); got != "preview vylor-chat-api+volumes" {
		t.Fatalf("preview must request volumes: %s", got)
	}

	// y must NOT confirm a typed prompt.
	m = run(t, m, key("y"))
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	for _, c := range fa.called() {
		if strings.HasPrefix(c, "down ") {
			t.Fatalf("ran down without the name: %v", fa.called())
		}
	}

	m = run(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m = typeText(t, m, "vylor-chat-api")
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if got := strings.Join(fa.called(), "|"); got != "preview vylor-chat-api+volumes|down vylor-chat-api+volumes" {
		t.Fatalf("calls=%s", got)
	}
	if m.modal != nil {
		t.Fatal("modal should close after confirming")
	}
}

func TestDownVolumesWrongNameDoesNotRun(t *testing.T) {
	m, fa, _ := withActions(t)
	m = run(t, m, key("D"))
	m = typeText(t, m, "vylor-chat-ap") // one short
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if m.modal == nil {
		t.Fatal("prompt should stay open")
	}
	if !strings.Contains(m.View(), "doesn't match") {
		t.Fatalf("mismatch not explained:\n%s", m.View())
	}
	for _, c := range fa.called() {
		if strings.HasPrefix(c, "down ") {
			t.Fatalf("ran with a wrong name: %v", fa.called())
		}
	}

	// Case matters.
	m = run(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m = typeText(t, m, "VYLOR-CHAT-API")
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	for _, c := range fa.called() {
		if strings.HasPrefix(c, "down ") {
			t.Fatalf("name check must be case-sensitive: %v", fa.called())
		}
	}
}

func TestDownVolumesCancel(t *testing.T) {
	m, fa, _ := withActions(t)
	m = run(t, m, key("D"))
	m = typeText(t, m, "vylor-chat-api")
	m = run(t, m, key("esc"))

	if m.modal != nil {
		t.Fatal("esc should cancel")
	}
	for _, c := range fa.called() {
		if strings.HasPrefix(c, "down ") {
			t.Fatalf("cancel ran down: %v", fa.called())
		}
	}
}

func TestTypedPromptEditing(t *testing.T) {
	m, _, _ := withActions(t)
	m = run(t, m, key("D"))
	m = typeText(t, m, "abc")
	m = run(t, m, tea.KeyMsg{Type: tea.KeyBackspace})
	if got := m.modal.(*confirm).typed; got != "ab" {
		t.Fatalf("backspace: %q", got)
	}
	m = run(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	if got := m.modal.(*confirm).typed; got != "" {
		t.Fatalf("ctrl+u: %q", got)
	}
	m = run(t, m, tea.KeyMsg{Type: tea.KeyBackspace}) // empty: must not panic
	// Multibyte input deletes whole characters.
	m = run(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'é'}})
	m = run(t, m, tea.KeyMsg{Type: tea.KeyBackspace})
	if got := m.modal.(*confirm).typed; got != "" {
		t.Fatalf("multibyte backspace left %q", got)
	}
}

func TestDangerPromptUsesRed(t *testing.T) {
	m, _, _ := withActions(t)
	m = run(t, m, key("D"))
	if !m.modal.(*confirm).danger {
		t.Fatal("volume deletion must use the destructive style")
	}
	m2, _, _ := withActions(t)
	m2 = run(t, m2, key("d"))
	if m2.modal.(*confirm).danger {
		t.Fatal("plain down is a caution (amber), not danger")
	}
}

// ---- 6.4 shell ------------------------------------------------------------

func TestShellRequiresRunningContainer(t *testing.T) {
	m, fa, _ := withActions(t)

	m = run(t, m, key("s")) // stacks pane
	if !strings.Contains(m.notice.text, "pick a container") {
		t.Fatalf("got %q", m.notice.text)
	}

	m = run(t, m, key("tab"))
	m = run(t, m, key("down"))
	m = run(t, m, key("down")) // swagger-ui is paused
	m = run(t, m, key("s"))
	if !strings.Contains(m.notice.text, "paused") || !strings.Contains(m.notice.text, "unpause") {
		t.Fatalf("got %q", m.notice.text)
	}
	if len(fa.called()) != 0 {
		t.Fatalf("no probe for a container that cannot have a shell: %v", fa.called())
	}
}

func TestShellProbeThenHandover(t *testing.T) {
	m, fa, _ := withActions(t)
	m = run(t, m, key("tab"))

	nm, cmd := m.Update(key("s"))
	m = nm.(Model)
	msg := cmd()
	check, ok := msg.(shellCheckMsg)
	if !ok {
		t.Fatalf("expected a probe first, got %T", msg)
	}
	if got := strings.Join(fa.called(), "|"); got != "shellcheck vylor-chat-api/redis" {
		t.Fatalf("calls=%s", got)
	}

	nm, cmd = m.Update(check)
	m = nm.(Model)
	if cmd == nil {
		t.Fatal("probe passed: the terminal should be handed over")
	}
	if m.busy != 0 {
		t.Fatalf("busy should clear once the shell takes over: %d", m.busy)
	}
	if len(m.log) != 1 || !strings.Contains(m.log[0].Command, "exec -T redis") {
		t.Fatalf("probe should be logged: %+v", m.log)
	}
}

func TestShellProbeFailureExplainsAndKeepsApp(t *testing.T) {
	m, fa, _ := withActions(t)
	fa.shell = runner.Result{Args: []string{"docker", "compose", "exec"}, ExitCode: 1, Err: errors.New("x")}
	m = run(t, m, key("tab"))
	m = run(t, m, key("s"))

	if !m.notice.isErr || !strings.Contains(m.notice.text, "No bash or sh") {
		t.Fatalf("notice=%+v", m.notice)
	}
	if m.busy != 0 {
		t.Fatalf("busy=%d", m.busy)
	}
	if len(m.stacks.stacks) == 0 {
		t.Fatal("app state must survive")
	}

	fa.shell = runner.Result{Args: []string{"docker"}, ExitCode: 1, Err: errors.New("x"), Stderr: "service \"redis\" is not running"}
	m = run(t, m, key("s"))
	if !strings.Contains(m.notice.text, "isn't running") {
		t.Fatalf("recognised errors should use their own wording: %q", m.notice.text)
	}
}

func TestShellExitReturnsToSameSelectionAndLogs(t *testing.T) {
	m, _, _ := withActions(t)
	m = run(t, m, key("tab"))
	m = run(t, m, key("down"))
	focus, sel, stack := m.focus, m.table.sel, m.stacks.selectedName()

	target := compose.Target{Stack: "vylor-chat-api", Service: "nginx"}
	m = run(t, m, shellExitMsg{target: target, took: 4 * time.Second})

	if m.focus != focus || m.table.sel != sel || m.stacks.selectedName() != stack {
		t.Fatalf("selection changed across the shell: focus %v->%v sel %d->%d", focus, m.focus, sel, m.table.sel)
	}
	last := m.log[len(m.log)-1]
	if !last.OK || !strings.Contains(last.Command, "exec nginx") || last.Duration != 4*time.Second {
		t.Fatalf("session not logged: %+v", last)
	}
}

func TestShellExitWithNonZeroIsNotAFailure(t *testing.T) {
	m, _, _ := withActions(t)
	target := compose.Target{Stack: "vylor-chat-api", Service: "redis"}

	// `exit 3`, or ctrl-c in the shell: a normal way to leave.
	exitErr := exec.Command("sh", "-c", "exit 3").Run()
	m = run(t, m, shellExitMsg{target: target, err: exitErr})
	if last := m.log[len(m.log)-1]; !last.OK {
		t.Fatalf("non-zero shell exit is not a failed action: %+v", last)
	}
	if m.notice.isErr {
		t.Fatalf("no error banner for a normal exit: %+v", m.notice)
	}

	// But failing to launch docker at all is a real failure.
	m = run(t, m, shellExitMsg{target: target, err: errors.New("fork/exec docker: no such file")})
	if last := m.log[len(m.log)-1]; last.OK {
		t.Fatalf("launch failure must be logged as failed: %+v", last)
	}
}

// ---- 6.5 failures ---------------------------------------------------------

func TestFailedActionShowsSummaryAndErrorOutput(t *testing.T) {
	m, fa, _ := withActions(t)
	fa.restart = runner.Result{
		Args: []string{"docker", "compose", "-p", "vylor-chat-api", "restart"}, ExitCode: 1,
		Err: errors.New("exit status 1"), Duration: 80 * time.Millisecond,
		Stderr: "Bind for 0.0.0.0:80 failed: port is already allocated\nsecond line",
	}
	m = run(t, m, key("r"))

	if len(m.log) != 1 || m.log[0].OK {
		t.Fatalf("failure must be logged as failed: %+v", m.log)
	}
	if !m.notice.isErr || !strings.Contains(m.notice.text, "already using that port") {
		t.Fatalf("plain-English summary missing: %+v", m.notice)
	}
	v := m.View()
	for _, want := range []string{"FAILED", "! Bind for 0.0.0.0:80 failed", "already using that port"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q:\n%s", want, v)
		}
	}
	if m.busy != 0 {
		t.Fatalf("busy=%d", m.busy)
	}
}

func TestSuccessClearsEarlierError(t *testing.T) {
	m, fa, _ := withActions(t)
	fa.restart = runner.Result{Args: []string{"docker", "x"}, ExitCode: 1, Err: errors.New("x"), Stderr: "boom"}
	m = run(t, m, key("r"))
	if !m.notice.isErr {
		t.Fatal("setup: expected an error")
	}
	fa.restart = runner.Result{}
	m = run(t, m, key("r"))
	if m.notice.text != "" {
		t.Fatalf("stale error survived a success: %+v", m.notice)
	}
}

func TestHintsAdvertiseActionKeys(t *testing.T) {
	m, _, _ := withActions(t)
	stacks := strings.Join(hintKeys(m), " ")
	for _, k := range []string{"r", "p", "d", "D"} {
		if !strings.Contains(" "+stacks+" ", " "+k+" ") {
			t.Errorf("stacks hints missing %q: %s", k, stacks)
		}
	}
	m = run(t, m, key("tab"))
	containers := strings.Join(hintKeys(m), " ")
	if !strings.Contains(" "+containers+" ", " s ") {
		t.Errorf("container hints missing shell: %s", containers)
	}
}

func TestModelWithoutActionsStillBrowses(t *testing.T) {
	be := newBackend()
	m, _ := boot(t, be) // no WithActions
	m = run(t, m, key("r"))
	if !strings.Contains(m.notice.text, "unavailable") {
		t.Fatalf("got %q", m.notice.text)
	}
}
