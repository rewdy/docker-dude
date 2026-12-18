package ui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/explain"
	"github.com/rewdy/docker-dude/internal/runner"
	"github.com/rewdy/docker-dude/internal/theme"
)

// WipeSource gathers what the wizard shows. Everything it does is read-only.
type WipeSource interface {
	Info(ctx context.Context, s compose.Stack, images []compose.ServiceImage) compose.WipeInfo
}

// ComposeWipe reads through the docker CLI.
type ComposeWipe struct{ Ex runner.Executor }

func (c ComposeWipe) Info(ctx context.Context, s compose.Stack, images []compose.ServiceImage) compose.WipeInfo {
	return compose.GatherWipeInfo(ctx, c.Ex, s, images)
}

// WithWipe enables the fresh-start wizard.
func (m Model) WithWipe(src WipeSource) Model {
	m.wipeSrc = src
	return m
}

// wipeRun is a fresh start in flight. The stack's files are captured when the
// wizard opens, because the stack leaves the stack list the moment its
// containers are removed and could no longer be found afterwards.
type wipeRun struct {
	active  bool
	stack   compose.Stack
	plan    compose.Plan
	wipe    compose.Wipe
	kept    []compose.Kept
	preview compose.Preview // dry-run resources reported as kept
	idx     int
	done    []string // command lines of completed steps
}

// Messages for the wizard.
type (
	wipePrepMsg struct {
		stack  compose.Stack
		images []compose.ServiceImage
		info   compose.WipeInfo
		env    compose.EnvProblem
		envErr error
		imgErr error
	}
	startWipeMsg struct {
		stack   compose.Stack
		plan    compose.Plan
		wipe    compose.Wipe
		kept    []compose.Kept
		preview compose.Preview
	}
	wipeStepMsg struct {
		idx int
		res runner.Result
	}
)

const busyWipeMsg = "A fresh start is running. Wait for it to finish before starting another action."

// wipeKey opens the wizard. It reads everything first (images, environment,
// sizes, who else uses each image, the removal dry run) and opens only when the
// environment is sound: a stack that cannot be started again must never be
// removed.
func (m Model) wipeKey() (Model, tea.Cmd) {
	stack, ok := m.selectedStack()
	switch {
	case m.act == nil || m.imgSrc == nil || m.wipeSrc == nil:
		return m.warn("The fresh-start wizard is unavailable."), nil
	case !ok:
		return m.warn("Select a stack first."), nil
	case m.running.active:
		return m.warn(busyPlanMsg), nil
	case m.wipeRun.active:
		return m.warn(busyWipeMsg), nil
	case m.vols.deleting.active:
		return m.warn(busyDeleteMsg), nil
	}
	src, wsrc := m.imgSrc, m.wipeSrc
	cs := append([]compose.Container(nil), m.table.rows...)
	m.busy++
	m.busyLabel = "preparing a fresh start for " + stack.Name
	m.notice = notice{}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 45*cmdTimeout/15*1)
		defer cancel()
		msg := wipePrepMsg{stack: stack}
		msg.env, msg.envErr = src.Env(ctx, stack)
		if msg.envErr != nil || !msg.env.OK() {
			return msg
		}
		if msg.images, msg.imgErr = src.Images(ctx, stack, cs); msg.imgErr != nil {
			return msg
		}
		msg.info = wsrc.Info(ctx, stack, msg.images)
		return msg
	}
}

func (m Model) onWipePrep(msg wipePrepMsg) (Model, tea.Cmd) {
	m.busy = max(0, m.busy-1)
	if m.stacks.selectedName() != msg.stack.Name {
		return m, nil
	}
	refuse := func(text string) (Model, tea.Cmd) {
		m.notice = notice{text: text, isErr: true}
		return m, nil
	}
	const outcome = "Nothing was removed."
	switch {
	case msg.envErr != nil:
		return refuse(outcome + " The compose files could not be read, so the stack could not be started again: " + firstLineOf(msg.envErr.Error()))
	case !msg.env.OK():
		return refuse(refusalText(msg.env, outcome))
	case msg.imgErr != nil:
		return refuse(outcome + " Could not read the stack's images: " + firstLineOf(msg.imgErr.Error()))
	}
	m.modal = newWizard(msg.stack, msg.images, msg.info, func(p compose.Plan, w compose.Wipe, kept []compose.Kept) tea.Cmd {
		return func() tea.Msg {
			return startWipeMsg{stack: msg.stack, plan: p, wipe: w, kept: kept, preview: msg.info.Preview}
		}
	})
	return m, nil
}

func (m Model) startWipe(msg startWipeMsg) (Model, tea.Cmd) {
	if m.wipeRun.active || m.running.active || m.vols.deleting.active || m.act == nil || msg.plan.Empty() {
		return m, nil
	}
	m.wipeRun = wipeRun{active: true, stack: msg.stack, plan: msg.plan, wipe: msg.wipe, kept: msg.kept, preview: msg.preview}
	m.busy++
	m.busyLabel = stepLabel(msg.plan, 0)
	m.notice = notice{}
	return m, m.wipeStepCmd(0)
}

func (m Model) wipeStepCmd(i int) tea.Cmd {
	act, st := m.act, m.wipeRun.plan.Steps[i]
	return func() tea.Msg {
		return wipeStepMsg{idx: i, res: act.RunStep(context.Background(), st)}
	}
}

func (m Model) onWipeStep(msg wipeStepMsg) (Model, tea.Cmd) {
	run := m.wipeRun
	if !run.active || msg.idx != run.idx {
		return m, nil
	}
	m.log = append(m.log, entryFrom(msg.res, m.clk.Now()))
	if msg.res.OK() {
		run.done = append(run.done, run.plan.Steps[msg.idx].CommandLine())
		if next := msg.idx + 1; next < len(run.plan.Steps) {
			run.idx = next
			m.wipeRun = run
			m.busyLabel = stepLabel(run.plan, next)
			return m, m.wipeStepCmd(next)
		}
		return m.endWipe(run, nil)
	}
	return m.endWipe(run, &msg.res)
}

// endWipe finishes a run and shows a result card saying what completed, what did
// not, and the state the stack is left in.
func (m Model) endWipe(run wipeRun, failed *runner.Result) (Model, tea.Cmd) {
	m.busy = max(0, m.busy-1)
	m.wipeRun = wipeRun{}

	card := &infoModal{accent: theme.Green}
	var lines []line
	add := func(color, text string) { lines = append(lines, line{text, color}) }

	if failed != nil {
		card.accent = theme.Red
		st := run.plan.Steps[run.idx]
		card.title = fmt.Sprintf("Fresh start stopped at %q", st.Label())
		add(theme.Red, explain.Failure(failed.Stderr))
		if raw := firstLineOf(failed.Stderr); raw != "" {
			add(theme.Dim, "Output: "+raw)
		}
		add("", "")
		add(theme.Mint, "Completed:")
		for _, c := range run.done {
			add(theme.Green, "  ok  "+c)
		}
		if len(run.done) == 0 {
			add(theme.Dim, "  (nothing)")
		}
		add(theme.Mint, "Failed:")
		add(theme.Red, "  "+run.plan.Steps[run.idx].CommandLine())
		add(theme.Mint, fmt.Sprintf("Not run: %d step(s)", len(run.plan.Steps)-run.idx-1))
		add("", "")
		if run.idx > 0 && run.plan.Steps[0].Kind == compose.StepDown {
			add(theme.Amber, "The stack is currently DOWN: its containers were already removed. "+
				"Fix the problem above, then start it again with: "+run.stack.CommandLine("up", "-d")+".")
		} else {
			add(theme.Green, "Nothing was removed: the stack is as it was.")
		}
	} else {
		card.title = "Fresh start finished"
		for _, c := range run.done {
			add(theme.Green, "ok  "+c)
		}
		add("", "")
		if run.wipe.Start {
			add(theme.Green, "The stack was started again on fresh images.")
		} else {
			add(theme.Amber, "The stack is down and will no longer appear in the stack list. "+
				"Start it again with: "+run.stack.CommandLine("up", "-d"))
		}
	}
	for _, k := range run.kept {
		add(theme.Dim, "Kept: "+k.Ref+" ("+k.Reason+")")
	}
	for _, it := range run.preview.Kept {
		add(theme.Dim, "Kept: "+it.Kind+" "+it.Name+" ("+run.preview.Reasons[it]+")")
	}
	card.lines = lines
	m.modal = card

	if m.checker != nil {
		m.checker.Reset()
	}
	m.resetImages()
	if m.polling {
		m.refreshAgain = true
		return m, nil
	}
	return m, m.startPoll()
}

// wipeExplainKeys are the cards for `?` while the wizard is open.
func wipeExplainKeys() []string {
	return []string{explain.WizardOverview, explain.WizardImages, explain.WizardVolumes, explain.WizardCache, explain.WizardOrder}
}

var _ = strings.TrimSpace
