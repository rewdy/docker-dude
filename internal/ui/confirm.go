package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/theme"
)

// line is one row of a confirmation body in a given colour.
type line struct {
	text  string
	color string
}

// confirm is a destructive-action prompt. With name == "" a single `y`
// confirms; otherwise the user must type name exactly and press enter.
type confirm struct {
	title         string
	body          []line
	danger        bool // red chrome instead of amber
	name          string
	typed         string
	mismatch      bool
	onYes         func() tea.Cmd
	window        listWindow // long target lists are paged
	hidden        int        // entries not visible at the last render
	promptVisible bool       // set false when the prompt cannot fit
}

func (c *confirm) hints() []hint {
	h := []hint{}
	if c.hidden > 0 {
		h = append(h, hint{"↑↓", "scroll"})
	}
	if c.name != "" {
		return append(h, hint{"enter", "confirm"}, hint{"ctrl+u", "clear"}, hint{"esc", "cancel"})
	}
	return append(h, hint{"y", "confirm"}, hint{"n/esc", "cancel"})
}

func (c *confirm) update(k tea.KeyMsg) (modal, tea.Cmd) {
	if k.String() == "esc" {
		return nil, nil
	}
	if c.name == "" {
		switch k.String() {
		case "up":
			c.window.move(-1)
		case "down":
			c.window.move(1)
		case "k":
			c.window.move(-1)
		case "j":
			c.window.move(1)
		case "y":
			if c.promptVisible {
				return nil, c.onYes()
			}
		case "n":
			return nil, nil
		}
		return c, nil
	}
	switch k.String() {
	case "up":
		c.window.move(-1)
		return c, nil
	case "down":
		c.window.move(1)
		return c, nil
	}
	switch k.Type {
	case tea.KeyEnter:
		if c.typed == c.name && c.promptVisible {
			return nil, c.onYes()
		}
		c.mismatch = true
	case tea.KeyBackspace:
		if _, size := utf8.DecodeLastRuneInString(c.typed); size > 0 {
			c.typed = c.typed[:len(c.typed)-size]
		}
		c.mismatch = false
	case tea.KeyCtrlU:
		c.typed, c.mismatch = "", false
	case tea.KeyRunes, tea.KeySpace:
		c.typed += string(k.Runes)
		if k.Type == tea.KeySpace {
			c.typed += " "
		}
		c.mismatch = false
	}
	return c, nil
}

func (c *confirm) view(width, height int, _ theme.Glyphs) string {
	accent := theme.Amber
	if c.danger {
		accent = theme.Red
	}
	boxW := min(width-2, 76)
	inner := max(boxW-4, 10)

	head := []string{theme.Fg(accent).Bold(true).Render(c.title), ""}
	var flex []string
	for _, l := range c.body {
		flex = append(flex, wrapLines(theme.Fg(l.color).Render(l.text), inner)...)
	}
	tail := []string{}
	if c.name != "" {
		tail = append(tail, "",
			theme.Fg(theme.Mint).Render(fmt.Sprintf("Type %q to confirm:", c.name)),
			theme.Fg(accent).Bold(true).Render("> "+c.typed+"_"))
		if c.mismatch {
			tail = append(tail, theme.Fg(theme.Red).Render("That doesn't match the stack name. Nothing was changed."))
		}
	}
	rows, hidden, tailFits := pagedRows(head, flex, tail, max(height-2, 1), &c.window)
	c.hidden, c.promptVisible = hidden, tailFits
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(accent)).
		Padding(0, 1).
		Width(boxW - 2).
		Render(strings.Join(rows, "\n"))
}

func itemLines(items []compose.Item, reasons map[compose.Item]string, color string) []line {
	var out []line
	for _, it := range items {
		text := fmt.Sprintf("  %s %s", it.Kind, it.Name)
		if r := reasons[it]; r != "" {
			text += " (" + r + ")"
		}
		out = append(out, line{text, color})
	}
	return out
}

// downConfirm builds the prompt for `down` from its dry-run preview. Plain down
// needs one keypress; deleting volumes needs the stack name typed.
func downConfirm(stack string, p compose.Preview, withVolumes bool, onYes func() tea.Cmd) *confirm {
	c := &confirm{onYes: onYes, promptVisible: true}
	if len(p.Remove) == 0 {
		c.body = append(c.body, line{"Nothing to remove: no containers or networks of this stack exist.", theme.Mint})
	} else {
		c.body = append(c.body, line{"This will stop and remove:", theme.Mint})
		c.body = append(c.body, itemLines(p.Remove, nil, theme.Amber)...)
	}
	if len(p.Kept) > 0 {
		c.body = append(c.body, line{"Left alone:", theme.Mint})
		c.body = append(c.body, itemLines(p.Kept, p.Reasons, theme.Dim)...)
	}
	c.body = append(c.body, line{"", theme.Mint})

	if withVolumes {
		c.title = fmt.Sprintf("Down %s AND DELETE its volumes?", stack)
		c.danger = true
		c.name = stack
		c.body = append(c.body, line{"Volumes hold your data (databases, uploads). Deleting them cannot be undone.", theme.Red})
	} else {
		c.title = fmt.Sprintf("Down %s?", stack)
		c.body = append(c.body, line{"Volumes are kept, so your data is safe and `up` brings it back.", theme.Green})
	}
	return c
}
