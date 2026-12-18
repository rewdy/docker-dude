package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/rewdy/docker-dude/internal/theme"
)

// hint is one key and what it does in the current context.
type hint struct{ key, label string }

// pinned hints survive truncation, so help and quit stay visible on narrow
// terminals; other hints are dropped from the end first.
func pinned(h hint) bool { return h.key == "?" || h.key == "q" }

func hintWidth(hs []hint) int {
	n := 0
	for i, h := range hs {
		n += lipgloss.Width(h.key) + 1 + lipgloss.Width(h.label)
		if i > 0 {
			n += 2
		}
	}
	return n
}

// hintBar renders hints on one line, dropping whatever does not fit.
func hintBar(hints []hint, width int) string {
	var rest, keep []hint
	for _, h := range hints {
		if pinned(h) {
			keep = append(keep, h)
		} else {
			rest = append(rest, h)
		}
	}
	out := append(append([]hint{}, rest...), keep...)
	for len(rest) > 0 && hintWidth(out) > width {
		rest = rest[:len(rest)-1]
		out = append(append([]hint{}, rest...), keep...)
	}
	for len(out) > 0 && hintWidth(out) > width { // tiny terminal: even the pinned ones do not fit
		out = out[:len(out)-1]
	}

	cells := make([]string, len(out))
	for i, h := range out {
		cells[i] = theme.Fg(theme.Blue).Bold(true).Render(h.key) + " " + theme.Fg(theme.Dim).Render(h.label)
	}
	return ansi.Truncate(strings.Join(cells, "  "), width, "")
}

// hints returns the keys valid right now. An open modal owns the whole bar.
func (m Model) hints() []hint {
	if m.modal != nil {
		return m.modal.hints()
	}
	if m.preflight != nil {
		return []hint{{"r", "retry"}, {"q", "quit"}}
	}
	if m.mode == modeVolumes {
		move := hint{"enter", "volumes"}
		sel := "select stack"
		if m.focus == paneContainers {
			move, sel = hint{"esc", "stacks"}, "select"
		}
		peek := []hint{}
		if m.focus == paneContainers {
			// d comes right after the cursor keys: it is the point of marking, so it
			// must survive a narrow hint bar, which drops from the end.
			peek = []hint{{"d", "delete"}, {"space", "mark"}, {"p", "peek"}, {"a", "mark unused"}, {"x", "clear"}}
		}
		out := append([]hint{{"↑↓", sel}}, peek...)
		return append(out, hint{"f", "filter"}, hint{"o", "sort"}, hint{"v", "back"}, move, hint{"?", "explain"}, hint{"q", "quit"})
	}
	if m.mode == modeImages {
		move := hint{"enter", "images"} // on the stacks: step into the list
		sel := "select stack"
		if m.focus == paneContainers {
			move, sel = hint{"esc", "stacks"}, "select"
		}
		return []hint{{"↑↓", sel}, {"f", "make fresh"}, {"F", "fresh: all"}, {"W", "fresh start"}, {"c", "re-check"}, {"i", "containers"}, move, {"?", "explain"}, {"q", "quit"}}
	}
	if m.focus == paneStacks {
		return []hint{{"↑↓", "select stack"}, {"i", "images"}, {"F", "make fresh"}, {"W", "fresh start"}, {"r", "restart"}, {"p", "pause"}, {"d", "down"}, {"D", "down+volumes"}, {"enter", "containers"}, {"?", "explain"}, {"q", "quit"}}
	}
	return []hint{{"↑↓", "select container"}, {"i", "images"}, {"f", "make fresh"}, {"r", "restart"}, {"p", "pause"}, {"s", "shell"}, {"esc", "stacks"}, {"?", "explain"}, {"q", "quit"}}
}
