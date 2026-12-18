package ui

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/explain"
	"github.com/rewdy/docker-dude/internal/runner"
)

// actionTimeout bounds a single action. `down` waits for containers to stop, so
// it needs far longer than the polling timeout.
const actionTimeout = 2 * time.Minute

// Actions runs user-initiated lifecycle commands. Calls block until the command
// finishes, so the UI only ever invokes them from a tea.Cmd.
type Actions interface {
	Restart(ctx context.Context, t compose.Target) runner.Result
	Pause(ctx context.Context, t compose.Target) runner.Result
	Unpause(ctx context.Context, t compose.Target) runner.Result
	DownPreview(ctx context.Context, stack string, withVolumes bool) (compose.Preview, runner.Result)
	Down(ctx context.Context, stack string, withVolumes bool) runner.Result
	ShellCheck(ctx context.Context, t compose.Target) runner.Result
	ShellCommand(t compose.Target) *exec.Cmd
	// RunStep runs one step of a make-fresh plan under the long plan timeout.
	RunStep(ctx context.Context, st compose.Step) runner.Result
}

// ComposeActions implements Actions with the docker compose CLI.
type ComposeActions struct{ Ex runner.Executor }

func (a ComposeActions) Restart(ctx context.Context, t compose.Target) runner.Result {
	return compose.Restart(ctx, a.Ex, t)
}
func (a ComposeActions) Pause(ctx context.Context, t compose.Target) runner.Result {
	return compose.Pause(ctx, a.Ex, t)
}
func (a ComposeActions) Unpause(ctx context.Context, t compose.Target) runner.Result {
	return compose.Unpause(ctx, a.Ex, t)
}
func (a ComposeActions) DownPreview(ctx context.Context, stack string, v bool) (compose.Preview, runner.Result) {
	return compose.DownPreview(ctx, a.Ex, stack, v)
}
func (a ComposeActions) Down(ctx context.Context, stack string, v bool) runner.Result {
	return compose.Down(ctx, a.Ex, stack, v)
}
func (a ComposeActions) ShellCheck(ctx context.Context, t compose.Target) runner.Result {
	return compose.ShellCheck(ctx, a.Ex, t)
}
func (a ComposeActions) ShellCommand(t compose.Target) *exec.Cmd { return compose.ShellCommand(t) }
func (a ComposeActions) RunStep(ctx context.Context, st compose.Step) runner.Result {
	return compose.RunStep(ctx, a.Ex, st)
}

// WithActions returns the model wired to an action runner.
func (m Model) WithActions(a Actions) Model {
	m.act = a
	return m
}

// Messages produced by actions.
type (
	previewMsg struct {
		stack       string
		withVolumes bool
		preview     compose.Preview
		res         runner.Result
	}
	shellCheckMsg struct {
		target compose.Target
		res    runner.Result
	}
	shellExitMsg struct {
		target compose.Target
		err    error
		took   time.Duration
	}
)

// noticeText is the one-line message above the hint bar.
type notice struct {
	text  string
	isErr bool
	good  bool // a completed action: shown in the success style
}

func (m Model) warn(text string) Model {
	m.notice = notice{text: text}
	return m
}

// run executes fn off the UI goroutine and reports its result as an ActionDoneMsg.
func (m Model) run(label string, fn func(ctx context.Context) runner.Result) (Model, tea.Cmd) {
	m.busy++
	m.busyLabel = label
	m.notice = notice{}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		return ActionDoneMsg{Result: fn(ctx)}
	}
}

// record logs a finished command, surfaces a failure, and refreshes the data.
func (m Model) record(res runner.Result) (Model, tea.Cmd) {
	m.log = append(m.log, entryFrom(res, m.clk.Now()))
	if res.OK() {
		m.notice = notice{}
	} else {
		m.notice = notice{text: explain.Failure(res.Stderr), isErr: true}
	}
	if m.polling {
		m.refreshAgain = true
		return m, nil
	}
	return m, m.startPoll()
}

// selection describes what an action key applies to.
type selection struct {
	target    compose.Target
	label     string
	container *compose.Container // nil when a whole stack is selected
}

func (m Model) selection() (selection, bool) {
	stack, ok := m.stacks.selected()
	if !ok {
		return selection{}, false
	}
	if m.focus == paneContainers {
		if c, ok := m.table.selected(); ok {
			return selection{
				target:    compose.Target{Stack: stack.Name, Service: c.Service},
				label:     c.Service,
				container: &c,
			}, true
		}
	}
	return selection{target: compose.Target{Stack: stack.Name}, label: stack.Name}, true
}

const oneOffMsg = "This is a one-off `compose run` container, which compose can't target by service. Use the docker CLI directly."

// guard returns a notice if the action cannot run, or "" when it can.
func (m Model) guard(s selection, ok bool) string {
	switch {
	case m.act == nil:
		return "Actions are unavailable."
	case !ok:
		return "Select a stack first."
	case m.running.active:
		return busyPlanMsg
	case m.wipeRun.active:
		return busyWipeMsg
	case m.vols.deleting.active:
		return busyDeleteMsg
	case s.container != nil && s.container.OneOff:
		return oneOffMsg
	}
	return ""
}

func (m Model) restartKey() (Model, tea.Cmd) {
	s, ok := m.selection()
	if msg := m.guard(s, ok); msg != "" {
		return m.warn(msg), nil
	}
	act := m.act
	return m.run("restarting "+s.label, func(ctx context.Context) runner.Result { return act.Restart(ctx, s.target) })
}

func (m Model) pauseKey() (Model, tea.Cmd) {
	s, ok := m.selection()
	if msg := m.guard(s, ok); msg != "" {
		return m.warn(msg), nil
	}
	act := m.act
	var running, paused bool
	if s.container != nil {
		running, paused = s.container.State == "running", s.container.State == "paused"
	} else {
		for _, c := range m.table.rows {
			running = running || c.State == "running"
			paused = paused || c.State == "paused"
		}
	}
	switch {
	case running: // pause wins when anything is running, so one key never half-applies
		return m.run("pausing "+s.label, func(ctx context.Context) runner.Result { return act.Pause(ctx, s.target) })
	case paused:
		return m.run("unpausing "+s.label, func(ctx context.Context) runner.Result { return act.Unpause(ctx, s.target) })
	}
	return m.warn("Only running or paused containers can be paused."), nil
}

// downKey starts a dry run; the confirmation modal opens when it returns.
func (m Model) downKey(withVolumes bool) (Model, tea.Cmd) {
	stack, ok := m.stacks.selected()
	switch {
	case m.act == nil:
		return m.warn("Actions are unavailable."), nil
	case !ok:
		return m.warn("Select a stack first."), nil
	case m.running.active:
		return m.warn(busyPlanMsg), nil
	case m.wipeRun.active:
		return m.warn(busyWipeMsg), nil
	case m.vols.deleting.active:
		return m.warn(busyDeleteMsg), nil
	}
	act := m.act
	m.busy++
	m.busyLabel = "previewing down for " + stack.Name
	m.notice = notice{}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		p, res := act.DownPreview(ctx, stack.Name, withVolumes)
		return previewMsg{stack: stack.Name, withVolumes: withVolumes, preview: p, res: res}
	}
}

func (m Model) onPreview(msg previewMsg) (Model, tea.Cmd) {
	m.busy = max(0, m.busy-1)
	m.log = append(m.log, entryFrom(msg.res, m.clk.Now()))
	if !msg.res.OK() {
		m.notice = notice{text: explain.Failure(msg.res.Stderr), isErr: true}
		return m, nil
	}
	act := m.act
	stack, withVolumes := msg.stack, msg.withVolumes
	runDown := func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		return ActionDoneMsg{Result: act.Down(ctx, stack, withVolumes)}
	}
	m.modal = downConfirm(stack, msg.preview, withVolumes, func() tea.Cmd {
		return func() tea.Msg { return startedMsg{label: "taking down " + stack, then: runDown} }
	})
	return m, nil
}

// startedMsg marks an action as running and then executes it. Confirmation
// modals return it so busy accounting stays in the model, not the modal.
type startedMsg struct {
	label string
	then  func() tea.Msg
}

func (m Model) onStarted(msg startedMsg) (Model, tea.Cmd) {
	m.busy++
	m.busyLabel = msg.label
	m.notice = notice{}
	return m, func() tea.Msg { return msg.then() }
}

// shellKey probes for a shell first, then hands over the terminal.
func (m Model) shellKey() (Model, tea.Cmd) {
	s, ok := m.selection()
	switch {
	case m.act == nil:
		return m.warn("Actions are unavailable."), nil
	case !ok:
		return m.warn("Select a stack first."), nil
	case m.running.active:
		return m.warn(busyPlanMsg), nil
	case m.wipeRun.active:
		return m.warn(busyWipeMsg), nil
	case m.vols.deleting.active:
		return m.warn(busyDeleteMsg), nil
	case s.container == nil:
		return m.warn("Press tab and pick a container to open a shell in."), nil
	case s.container.OneOff:
		return m.warn(oneOffMsg), nil
	case s.container.State != "running":
		return m.warn(fmt.Sprintf("%s is %s. A shell needs a running container: restart or unpause it first.", s.label, s.container.State)), nil
	}
	act := m.act
	m.busy++
	m.busyLabel = "checking for a shell in " + s.label
	m.notice = notice{}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
		defer cancel()
		return shellCheckMsg{target: s.target, res: act.ShellCheck(ctx, s.target)}
	}
}

func (m Model) onShellCheck(msg shellCheckMsg) (Model, tea.Cmd) {
	m.busy = max(0, m.busy-1)
	m.log = append(m.log, entryFrom(msg.res, m.clk.Now()))
	if !msg.res.OK() {
		text, known := explain.Summarize(msg.res.Stderr)
		if !known && msg.res.ExitCode == 1 {
			text = "No bash or sh found in this container, so a shell can't be opened."
		}
		m.notice = notice{text: text, isErr: true}
		return m, nil
	}
	start := time.Now()
	t := msg.target
	return m, tea.ExecProcess(m.act.ShellCommand(t), func(err error) tea.Msg {
		return shellExitMsg{target: t, err: err, took: time.Since(start)}
	})
}

// onShellExit logs the finished session. A shell that exits non-zero (the last
// command failed, or ctrl-c) is a normal ending, not a failed action.
func (m Model) onShellExit(msg shellExitMsg) (Model, tea.Cmd) {
	args := append([]string{"docker"}, compose.ShellArgs(msg.target)...)
	res := runner.Result{Args: args, Duration: msg.took}
	var exitErr *exec.ExitError
	if msg.err != nil && !errors.As(msg.err, &exitErr) {
		res.ExitCode, res.Err, res.Stderr = -1, msg.err, msg.err.Error()
	}
	return m.record(res)
}

// busyLine and noticeLine render the status row above the hint bar.
func (m Model) statusText() (string, bool, bool) {
	switch {
	case m.busy > 0:
		return "working: " + m.busyLabel + "...", false, true
	case m.notice.text != "":
		return strings.TrimSpace(m.notice.text), m.notice.isErr, false
	}
	return "", false, false
}
