package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"docker-dude/internal/theme"
)

// wrapLines wraps already-styled text to width and returns one element per
// visual line, so callers can count rows exactly.
func wrapLines(styled string, width int) []string {
	if styled == "" {
		return []string{""}
	}
	return strings.Split(lipgloss.NewStyle().Width(max(width, 1)).Render(styled), "\n")
}

// fitRows lays out a modal in room rows without ever hiding what must stay
// visible. head (the title) and tail (a confirmation prompt) are kept; flex (the
// long list between them) is what gets shortened, with a marker saying so.
//
// A truncated modal that loses its bottom rows would hide the "type the stack
// name" prompt on exactly the screens where it matters most.
func fitRows(head, flex, tail []string, room int) []string {
	room = max(room, 1)
	total := len(head) + len(flex) + len(tail)
	if total <= room {
		return concat(head, flex, tail)
	}
	if avail := room - len(head) - len(tail); avail >= 1 {
		keep := avail - 1
		marker := theme.Fg(theme.Dim).Render(fmt.Sprintf("...and %d more line(s)", len(flex)-keep))
		return concat(head, flex[:keep], []string{marker}, tail)
	}
	// Not even the title and the tail fit: keep the tail, then as much title as fits.
	if len(tail) >= room {
		return tail[len(tail)-room:]
	}
	return concat(head[:min(len(head), room-len(tail))], tail)
}

func concat(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}
