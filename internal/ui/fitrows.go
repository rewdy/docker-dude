package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/theme"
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

// listWindow is the slice of a long flex list that a modal currently shows.
// pagedRows records the list size and visible count here so key handlers can
// move the window by the same amount the renderer uses.
type listWindow struct {
	first int
	count int
	keep  int
}

func (w *listWindow) move(delta int) {
	if w.count <= w.keep || w.keep <= 0 {
		w.first = 0
		return
	}
	w.first = max(0, min(w.first+delta, w.count-w.keep))
}

func (w *listWindow) reset() { w.first = 0 }

// pagedRows lays out head/tail with a window of flex, reserving one row for a
// marker when flex does not fit. The marker says how many entries are hidden
// above and below the window, so every entry can be reached with the arrow keys.
// It returns the rows, the hidden count and whether the tail fully fit.
func pagedRows(head, flex, tail []string, room int, w *listWindow) ([]string, int, bool) {
	room = max(room, 1)
	tailFits := len(tail) <= room
	if len(head)+len(flex)+len(tail) <= room {
		w.reset()
		w.count, w.keep = len(flex), len(flex)
		return fitRows(head, flex, tail, room), 0, tailFits
	}
	avail := room - len(head) - len(tail) - 1
	if avail < 1 {
		w.count, w.keep = len(flex), 0
		return fitRows(head, nil, tail, room), len(flex), tailFits
	}
	w.count, w.keep = len(flex), avail
	w.first = max(0, min(w.first, w.count-w.keep))
	end := min(w.first+w.keep, w.count)
	before, after := w.first, w.count-end
	marker := ""
	switch {
	case before > 0 && after > 0:
		marker = fmt.Sprintf("^ %d above, v %d more: up/down to scroll", before, after)
	case after > 0:
		marker = fmt.Sprintf("v %d more: down to scroll", after)
	default:
		marker = fmt.Sprintf("^ %d above: up to scroll", before)
	}
	return concat(head, flex[w.first:end], []string{theme.Fg(theme.Dim).Render(marker)}, tail), before + after, tailFits
}

// pagedRowsW is pagedRows over rows that may be wider than the box. Wrapping
// happens first so one element is one physical row and the budget stays exact.
func pagedRowsW(head, flex, tail []string, width, room int, w *listWindow) ([]string, int, bool) {
	wrap := func(in []string) []string {
		var out []string
		for _, r := range in {
			out = append(out, wrapLines(r, width)...)
		}
		return out
	}
	return pagedRows(wrap(head), wrap(flex), wrap(tail), room, w)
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
