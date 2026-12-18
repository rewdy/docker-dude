package ui

import (
	"fmt"
	"strings"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/theme"
)

// stacksPane lists compose stacks with a selection cursor.
type stacksPane struct {
	stacks []compose.Stack
	sel    int
}

// setStacks replaces the list, keeping the selection on the same stack name
// when it still exists, otherwise clamping the index.
func (p *stacksPane) setStacks(next []compose.Stack) {
	prev := p.selectedName()
	p.stacks = next
	if prev != "" {
		for i, s := range next {
			if s.Name == prev {
				p.sel = i
				return
			}
		}
	}
	p.sel = max(0, min(p.sel, len(next)-1))
}

func (p *stacksPane) selectedName() string {
	if p.sel < 0 || p.sel >= len(p.stacks) {
		return ""
	}
	return p.stacks[p.sel].Name
}

// selected returns the selected stack, if any.
func (p *stacksPane) selected() (compose.Stack, bool) {
	if p.sel < 0 || p.sel >= len(p.stacks) {
		return compose.Stack{}, false
	}
	return p.stacks[p.sel], true
}

func (p *stacksPane) move(delta int) {
	if len(p.stacks) == 0 {
		return
	}
	p.sel = max(0, min(p.sel+delta, len(p.stacks)-1))
}

// view renders the pane body (no title) in width x height.
func (p *stacksPane) view(width, height int, g theme.Glyphs, focused bool) string {
	if len(p.stacks) == 0 {
		return emptyState("no stacks running", width, height, g)
	}
	start, end := window(len(p.stacks), p.sel, height)
	rows := make([]string, 0, height)
	for i := start; i < end; i++ {
		rows = append(rows, p.row(p.stacks[i], i == p.sel, width, focused))
	}
	dots := theme.Fg(theme.Dim).Render(g.DotFill(width))
	for len(rows) < height {
		rows = append(rows, dots)
	}
	return strings.Join(rows, "\n")
}

func (p *stacksPane) row(s compose.Stack, selected bool, width int, focused bool) string {
	marker := "  "
	if selected {
		marker = "> "
	}
	count := fmt.Sprintf("%d up", s.Running)
	nameW := max(width-len(marker)-len(count)-1, 1)
	line := marker + fit(s.Name, nameW) + " " + count
	switch {
	case selected && focused:
		return theme.Fg(theme.Mint).Background(lipglossColor(theme.Surface)).Bold(true).Render(fit(line, width))
	case selected:
		return theme.Fg(theme.Mint).Render(fit(line, width))
	case s.Running == 0:
		return theme.Fg(theme.Dim).Render(fit(line, width))
	default:
		return theme.Fg(theme.Mint).Render(fit(line, width))
	}
}
