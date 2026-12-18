package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/rewdy/docker-dude/internal/theme"
)

// titleBar renders "TITLE ╱╱╱╱╱" across width. Focused panes use the blue accent.
func titleBar(title string, width int, g theme.Glyphs, focused bool) string {
	style := theme.Fg(theme.Dim).Bold(true)
	if focused {
		style = theme.Fg(theme.Blue).Bold(true)
	}
	fill := width - lipgloss.Width(title) - 1
	if fill < 1 {
		return style.Render(ansi.Truncate(title, width, ""))
	}
	return style.Render(title) + " " + theme.Fg(theme.Dim).Render(g.SlantFill(fill))
}

// emptyState renders a message over a dotted field of the given size.
func emptyState(msg string, width, height int, g theme.Glyphs) string {
	lines := make([]string, 0, height)
	lines = append(lines, theme.Fg(theme.Mint).Render(ansi.Truncate(msg, width, "…")))
	dots := theme.Fg(theme.Dim).Render(g.DotFill(width))
	for len(lines) < height {
		lines = append(lines, dots)
	}
	return strings.Join(lines[:max(height, 1)], "\n")
}

// fit truncates s to width with an ellipsis and right-pads with spaces.
func fit(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = ansi.Truncate(s, width, "…")
	if pad := width - lipgloss.Width(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}
