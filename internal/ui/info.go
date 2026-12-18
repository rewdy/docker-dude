package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/theme"
)

// infoModal is a read-only card, used for the result of a fresh start.
type infoModal struct {
	title  string
	lines  []line
	accent string // border and title colour
}

func (i *infoModal) hints() []hint { return []hint{{"esc", "close"}} }

func (i *infoModal) update(k tea.KeyMsg) (modal, tea.Cmd) {
	switch k.String() {
	case "esc", "enter", "q", "?":
		return nil, nil
	}
	return i, nil
}

func (i *infoModal) tall() {}

func (i *infoModal) view(width, height int, _ theme.Glyphs) string {
	boxW := min(width-2, 100)
	inner := max(boxW-4, 20)
	wrap := lipgloss.NewStyle().Width(inner)

	rows := []string{theme.Fg(i.accent).Bold(true).Render(i.title), ""}
	for _, l := range i.lines {
		if l.text == "" {
			rows = append(rows, "")
			continue
		}
		rows = append(rows, wrap.Render(theme.Fg(l.color).Render(l.text)))
	}
	all := strings.Split(strings.Join(rows, "\n"), "\n")
	if room := height - 2; room > 0 && len(all) > room {
		all = append(all[:room-1:room-1], theme.Fg(theme.Dim).Render("..."))
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(i.accent)).
		Padding(0, 1).
		Width(boxW - 2).
		Render(strings.Join(all, "\n"))
}
