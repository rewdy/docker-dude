package ui

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/explain"
	"github.com/rewdy/docker-dude/internal/runner"
)

// runState is a make-fresh plan in flight. Steps run one at a time so the status
// line can name the current one and the interface stays responsive between them.
type runState struct {
	active bool
	plan   compose.Plan
	images []compose.ServiceImage
	idx    int
}

const busyPlanMsg = "A refresh is running. Wait for it to finish before starting another action."

// Messages for the make-fresh flow.
type (
	// freshPrepMsg carries everything checked before a plan may be shown.
	freshPrepMsg struct {
		stack    compose.Stack
		services []string
		images   []compose.ServiceImage
		env      compose.EnvProblem
		envErr   error
		imgErr   error
	}
	startPlanMsg struct {
		plan   compose.Plan
		images []compose.ServiceImage
	}
	stepDoneMsg struct {
		idx int
		res runner.Result
	}
)

// freshKey starts make-fresh for the selected service, or for the whole stack
// (whole, or when the stacks pane is focused). Nothing that changes state runs
// here: it first re-reads the stack's images and environment, and only a clean
// result opens the plan for confirmation.
func (m Model) freshKey(whole bool) (Model, tea.Cmd) {
	stack, ok := m.selectedStack()
	switch {
	case m.act == nil || m.imgSrc == nil:
		return m.warn("Making images fresh is unavailable."), nil
	case !ok:
		return m.warn("Select a stack first."), nil
	case m.running.active:
		return m.warn(busyPlanMsg), nil
	case m.wipeRun.active:
		return m.warn(busyWipeMsg), nil
	case m.vols.deleting.active:
		return m.warn(busyDeleteMsg), nil
	}

	var services []string
	if !whole && m.focus == paneContainers {
		if m.mode == modeImages {
			r, ok := m.images.selected()
			if !ok {
				return m.warn("No image is selected."), nil
			}
			services = []string{r.Image.Service}
		} else {
			c, ok := m.table.selected()
			if !ok {
				return m.warn("No container is selected."), nil
			}
			if c.OneOff {
				return m.warn(oneOffMsg), nil
			}
			services = []string{c.Service}
		}
	}

	label := stack.Name
	if len(services) == 1 {
		label = services[0]
	}
	src := m.imgSrc
	cs := append([]compose.Container(nil), m.table.rows...)
	m.busy++
	m.busyLabel = "checking " + label + " before refreshing"
	m.notice = notice{}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
		defer cancel()
		msg := freshPrepMsg{stack: stack, services: services}
		msg.env, msg.envErr = src.Env(ctx, stack)
		if msg.envErr == nil && msg.env.OK() {
			msg.images, msg.imgErr = src.Images(ctx, stack, cs)
		}
		return msg
	}
}

func (m Model) onFreshPrep(msg freshPrepMsg) (Model, tea.Cmd) {
	m.busy = max(0, m.busy-1)
	if m.stacks.selectedName() != msg.stack.Name {
		return m, nil // the user moved on while it was being checked
	}
	fail := func(text string) (Model, tea.Cmd) {
		m.notice = notice{text: text, isErr: true}
		return m, nil
	}
	switch {
	case msg.envErr != nil:
		return fail("Nothing was changed. The compose files could not be read: " + firstLineOf(msg.envErr.Error()))
	case !msg.env.OK():
		return fail(refusalText(msg.env, "Nothing was changed."))
	case msg.imgErr != nil:
		return fail("Nothing was changed. The stack's images could not be read: " + firstLineOf(msg.imgErr.Error()))
	}

	plan := compose.MakeFresh(msg.stack, msg.images, msg.services, false)
	if plan.Empty() {
		m.notice = notice{text: "Nothing to refresh: " + skippedText(plan)}
		return m, nil
	}
	images := msg.images
	m.modal = newPlanModal(plan, images, func(p compose.Plan) tea.Cmd {
		return func() tea.Msg { return startPlanMsg{plan: p, images: images} }
	})
	return m, nil
}

func skippedText(p compose.Plan) string {
	if len(p.Skipped) == 0 {
		return "no matching services."
	}
	names := make([]string, 0, len(p.Skipped))
	for n := range p.Skipped {
		names = append(names, n)
	}
	sort.Strings(names)
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = n + " (" + p.Skipped[n] + ")"
	}
	return strings.Join(parts, "; ") + "."
}

func (m Model) startPlan(msg startPlanMsg) (Model, tea.Cmd) {
	if m.running.active || m.vols.deleting.active || m.act == nil || msg.plan.Empty() {
		return m, nil
	}
	m.running = runState{active: true, plan: msg.plan, images: msg.images}
	m.busy++
	m.busyLabel = stepLabel(msg.plan, 0)
	m.notice = notice{}
	return m, m.runStepCmd(0)
}

func stepLabel(p compose.Plan, i int) string {
	return fmt.Sprintf("step %d/%d: %s", i+1, len(p.Steps), p.Steps[i].Label())
}

func (m Model) runStepCmd(i int) tea.Cmd {
	act, st := m.act, m.running.plan.Steps[i]
	return func() tea.Msg {
		// The step carries its own 30 minute limit; polling's 15 seconds would
		// abandon any real pull.
		return stepDoneMsg{idx: i, res: act.RunStep(context.Background(), st)}
	}
}

func (m Model) onStepDone(msg stepDoneMsg) (Model, tea.Cmd) {
	if !m.running.active || msg.idx != m.running.idx {
		return m, nil
	}
	m.log = append(m.log, entryFrom(msg.res, m.clk.Now()))
	plan := m.running.plan
	if !msg.res.OK() {
		return m.endPlan(plan, msg.idx, &msg.res)
	}
	if next := msg.idx + 1; next < len(plan.Steps) {
		m.running.idx = next
		m.busyLabel = stepLabel(plan, next)
		return m, m.runStepCmd(next)
	}
	return m.endPlan(plan, len(plan.Steps), nil)
}

// endPlan finishes a run: it reports the result, forgets the registry answers for
// what was touched so the next check is real, and refreshes everything.
func (m Model) endPlan(plan compose.Plan, completed int, failed *runner.Result) (Model, tea.Cmd) {
	images := m.running.images
	m.busy = max(0, m.busy-1)
	m.running = runState{}

	if failed != nil {
		m.notice = notice{text: failureText(plan, completed, failed), isErr: true}
	} else {
		m.notice = notice{text: successText(plan), good: true}
	}

	if m.checker != nil {
		touched := map[string]bool{}
		for _, st := range plan.Steps[:min(completed+1, len(plan.Steps))] {
			touched[st.Service] = true
		}
		for _, img := range images {
			if touched[img.Service] {
				m.checker.Forget(img.Ref)
			}
		}
	}
	if m.polling {
		m.refreshAgain = true
		return m, nil
	}
	return m, m.startPoll()
}

// successText names what was refreshed and, separately, what was left stopped.
func successText(p compose.Plan) string {
	var fresh, stopped []string
	for _, st := range p.Steps {
		if st.Kind != compose.StepUp && !slices.Contains(fresh, st.Service) {
			fresh = append(fresh, st.Service)
		}
	}
	var names []string
	for svc, why := range p.Skipped {
		if strings.HasPrefix(why, "not running") {
			names = append(names, svc)
		}
	}
	sort.Strings(names)
	stopped = names

	text := "Made fresh: " + strings.Join(fresh, ", ") + "."
	if len(stopped) > 0 {
		text += " Left stopped: " + strings.Join(stopped, ", ") + "."
	}
	return text
}

// failureText leads with what the user must know (where it stopped, whether the
// running container was touched), then the plain-English cause. The status line
// is one row and truncates from the right, so the order matters.
func failureText(plan compose.Plan, completed int, failed *runner.Result) string {
	st := plan.Steps[completed]
	head := fmt.Sprintf("Stopped at %q", st.Label())
	if st.Kind != compose.StepUp {
		head += ", container untouched"
	}
	if left := len(plan.Steps) - completed - 1; left > 0 {
		head += fmt.Sprintf(", %d step(s) not run", left)
	}
	return head + ". " + explain.Failure(failed.Stderr)
}

// refusalText states the outcome first, then the cause. The status line is one
// row and cuts off at the right edge, so "nothing was changed" must come before
// the explanation, not after it.
func refusalText(p compose.EnvProblem, outcome string) string {
	return outcome + " " + p.Short()
}
