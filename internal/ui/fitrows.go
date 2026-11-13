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

// fitRowsW is fitRows for rows that may be wider than the box. Each row is first
// wrapped to width, so one element is one physical line and the row budget is
// exact. Without that, lipgloss wraps a long row inside the box afterwards, the
// box grows past the room it was given, and what falls off the bottom is the
// prompt. head and tail are wrapped too, so a long warning is never truncated.
func fitRowsW(head, flex, tail []string, width, room int) []string {
	wrap := func(in []string) []string {
		var out []string
		for _, r := range in {
			out = append(out, wrapLines(r, width)...)
		}
		return out
	}
	return fitRows(wrap(head), wrap(flex), wrap(tail), room)
}
