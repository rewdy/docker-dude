package ui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"docker-dude/internal/compose"
	"docker-dude/internal/theme"
)

// planModal shows the exact commands a make-fresh will run and asks for one
// keypress. The no-cache toggle is offered only when the plan builds something.
type planModal struct {
	plan   compose.Plan
	images []compose.ServiceImage
	onYes  func(compose.Plan) tea.Cmd
}

func newPlanModal(p compose.Plan, images []compose.ServiceImage, onYes func(compose.Plan) tea.Cmd) *planModal {
	return &planModal{plan: p, images: images, onYes: onYes}
}

func (p *planModal) hints() []hint {
	h := []hint{{"y", "run"}}
	if p.plan.HasBuild() {
		h = append(h, hint{"t", "no-cache"})
	}
	return append(h, hint{"n/esc", "cancel"})
}

func (p *planModal) update(k tea.KeyMsg) (modal, tea.Cmd) {
	switch k.String() {
	case "y":
		return nil, p.onYes(p.plan)
	case "n", "esc":
		return nil, nil
	case "t":
		if p.plan.HasBuild() {
			p.plan = p.plan.WithNoCache(!p.plan.NoCache, p.images)
		}
	}
	return p, nil
}

func (p *planModal) services() []string {
	var out []string
	for _, st := range p.plan.Steps {
		if st.Service != "" && !slices.Contains(out, st.Service) {
			out = append(out, st.Service)
		}
	}
	return out
}

func (p *planModal) title() string {
	svcs := p.services()
	if len(svcs) == 1 {
		return fmt.Sprintf("Make %s fresh?", svcs[0])
	}
	return fmt.Sprintf("Make %d services of %s fresh?", len(svcs), p.plan.Stack.Name)
}

func (p *planModal) view(width, height int, _ theme.Glyphs) string {
	boxW := min(width-2, 92)
	inner := max(boxW-4, 20)

	head := []string{theme.Fg(theme.Amber).Bold(true).Render(p.title()), ""}

	var steps []string
	for i, st := range p.plan.Steps {
		steps = append(steps, theme.Fg(theme.Dim).Render(fmt.Sprintf("%d. %s", i+1, st.Note)))
		parts := st.Parts()
		for _, l := range wrapParts(parts, inner-3, inner-3) {
			steps = append(steps, "   "+theme.Fg(theme.Mint).Render(l))
		}
	}

	var tail []string
	if len(p.plan.Skipped) > 0 {
		names := make([]string, 0, len(p.plan.Skipped))
		for n := range p.plan.Skipped {
			names = append(names, n)
		}
		sort.Strings(names)
		tail = append(tail, "")
		for _, n := range names {
			tail = append(tail, theme.Fg(theme.Dim).Render(truncate(fmt.Sprintf("Left out: %s (%s)", n, p.plan.Skipped[n]), inner)))
		}
	}
	tail = append(tail, "")
	if slices.ContainsFunc(p.plan.Steps, func(s compose.Step) bool { return s.Kind == compose.StepUp }) {
		tail = append(tail, theme.Fg(theme.Amber).Render("These containers are briefly interrupted while they are recreated."))
	} else {
		tail = append(tail, theme.Fg(theme.Mint).Render("Nothing is restarted: images are fetched only."))
	}
	tail = append(tail, theme.Fg(theme.Green).Render("Volumes are kept."))
	if p.plan.HasBuild() {
		state := "off"
		if p.plan.NoCache {
			state = "ON: every layer is rebuilt"
		}
		tail = append(tail, theme.Fg(theme.Mint).Render("No cache: "+state))
	}

	// Keep the box inside the screen: trim the command list, never the notes.
	room := height - 2 - len(head) - len(tail)
	if room < 1 {
		room = 1
	}
	if len(steps) > room {
		more := len(steps) - (room - 1)
		steps = append(steps[:room-1:room-1], theme.Fg(theme.Dim).Render(fmt.Sprintf("...and %d more line(s)", more)))
	}

	rows := append(append(head, steps...), tail...)
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(theme.Amber)).
		Padding(0, 1).
		Width(boxW - 2).
		Render(strings.Join(rows, "\n"))
}

func truncate(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r)) > w-1 {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}
