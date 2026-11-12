package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"docker-dude/internal/theme"
)

// hint is one key and what it does in the current context.
type hint struct{ key, label string }

// hintBar renders hints on one line, dropping whatever does not fit.
func hintBar(hints []hint, width int) string {
	var b strings.Builder
	used := 0
	for i, h := range hints {
		cell := theme.Fg(theme.Blue).Bold(true).Render(h.key) + " " + theme.Fg(theme.Dim).Render(h.label)
		w := len(h.key) + 1 + len(h.label)
		if i > 0 {
			w += 2
		}
		if used+w > width {
			break
		}
		if i > 0 {
			b.WriteString("  ")
		}
		b.WriteString(cell)
		used += w
	}
	return ansi.Truncate(b.String(), width, "")
}

// hints returns the keys valid right now. An open modal owns the whole bar.
func (m Model) hints() []hint {
	if m.modal != nil {
		return m.modal.hints()
	}
	if m.preflight != nil {
		return []hint{{"r", "retry"}, {"q", "quit"}}
	}
	if m.focus == paneStacks {
		return []hint{{"↑↓", "select stack"}, {"r", "restart"}, {"p", "pause"}, {"d", "down"}, {"D", "down+volumes"}, {"tab", "containers"}, {"?", "explain"}, {"q", "quit"}}
	}
	return []hint{{"↑↓", "select container"}, {"r", "restart"}, {"p", "pause"}, {"s", "shell"}, {"tab", "stacks"}, {"?", "explain"}, {"q", "quit"}}
}
