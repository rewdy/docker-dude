package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/theme"
)

// peekCard shows what is inside a volume: its top-level entries, largest first,
// scrolling when there are more than fit. The command that produced it is shown,
// so the user can run the same thing themselves.
type peekCard struct {
	volume compose.Volume
	peek   compose.Peek
	err    *compose.PeekError
	raw    string // first lines of the raw output, shown with a failure
	scroll int
	rows   int // entry rows at the last render
	room   int // entry rows that fit at the last render
}

func (c *peekCard) tall() {}

func (c *peekCard) hints() []hint {
	h := []hint{{"esc", "close"}}
	if c.rows > c.room && c.room > 0 {
		h = append([]hint{{"↑↓", "scroll"}}, h...)
	}
	return h
}

func (c *peekCard) update(k tea.KeyMsg) (modal, tea.Cmd) {
	switch k.String() {
	case "esc", "q", "enter", "p":
		return nil, nil
	case "down", "j":
		c.scroll++ // clamped when drawn, which is the only place the height is known
	case "up", "k":
		c.scroll = max(c.scroll-1, 0)
	case "pgdown", " ":
		c.scroll += max(c.room-1, 1)
	case "pgup":
		c.scroll = max(c.scroll-max(c.room-1, 1), 0)
	}
	return c, nil
}

// peekEntryRows renders the entry lines, with sizes right-aligned.
func peekEntryRows(entries []compose.PeekEntry, width int) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		size := compose.Size{Bytes: e.Bytes, Known: true}.Human()
		name := truncate(e.Name, max(width-len(size)-2, 4))
		pad := max(width-lipgloss.Width(name)-len(size), 1)
		out[i] = theme.Fg(theme.Mint).Render(name) + strings.Repeat(" ", pad) + theme.Fg(theme.Dim).Render(size)
	}
	return out
}

func (c *peekCard) view(width, height int, _ theme.Glyphs) string {
	boxW := min(width-2, 100)
	inner := max(boxW-4, 20)
	accent := theme.Blue
	if c.err != nil {
		accent = theme.Amber
	}

	head := []string{
		theme.Fg(accent).Bold(true).Render("Inside " + c.volume.Name),
		theme.Fg(theme.Dim).Render(truncate("read-only, nothing was changed", inner)),
		"",
	}
	var body []string
	var tail []string

	switch {
	case c.err != nil:
		for _, l := range wrapLines(theme.Fg(theme.Mint).Render(c.err.Message()), inner) {
			body = append(body, l)
		}
		if c.raw != "" {
			body = append(body, "", theme.Fg(theme.Dim).Render("Output:"))
			for l := range strings.SplitSeq(c.raw, "\n") {
				body = append(body, theme.Fg(theme.Dim).Render(truncate("  "+l, inner)))
			}
		}
	case c.peek.Empty:
		body = append(body, theme.Fg(theme.Mint).Render("This volume is empty."))
	default:
		total := compose.Size{Bytes: c.peek.Total, Known: true}.Human()
		head = append(head, theme.Fg(theme.Mint).Render(fmt.Sprintf("%d entries, %s in total, largest first", len(c.peek.Entries), total)), "")
		body = peekEntryRows(c.peek.Entries, inner)
		if len(c.peek.Entries) >= compose.PeekLimit {
			tail = append(tail, theme.Fg(theme.Amber).Render(fmt.Sprintf("Only the %d largest entries are listed.", compose.PeekLimit)))
		}
	}
	if c.peek.Command != "" {
		tail = append(tail, "", theme.Fg(theme.Dim).Render("Command:"))
		for _, l := range wrapParts(strings.Fields(c.peek.Command), inner-2, inner-4) {
			tail = append(tail, "  "+theme.Fg(theme.Dim).Render(l))
		}
	}

	// Rows left for the entries once the head, tail, the scroll marker and the
	// border are accounted for. A card taller than that scrolls.
	room := max(height-2-len(head)-len(tail), 1)
	c.rows, c.room = len(body), room
	shown := body
	if len(body) > room {
		keep := max(room-1, 1)
		c.scroll = min(c.scroll, len(body)-keep)
		shown = append([]string{}, body[c.scroll:min(c.scroll+keep, len(body))]...)
		more := len(body) - (c.scroll + keep)
		switch {
		case more > 0:
			shown = append(shown, theme.Fg(theme.Amber).Render(fmt.Sprintf("v %d more entr(ies): down to scroll", more)))
		default:
			shown = append(shown, theme.Fg(theme.Dim).Render("(end)  up to scroll back"))
		}
	} else {
		c.scroll = 0
	}

	rows := fitRows(head, shown, tail, height-2)
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(accent)).
		Padding(0, 1).
		Width(boxW - 2).
		Render(strings.Join(rows, "\n"))
}
