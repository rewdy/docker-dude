package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/explain"
	"github.com/rewdy/docker-dude/internal/theme"
)

// modal is an overlay that takes over the keyboard until it closes. The
// explainer, confirmations and typed-name prompts are all modals.
type modal interface {
	hints() []hint
	// update handles a key. A nil modal in the result means "closed".
	update(k tea.KeyMsg) (modal, tea.Cmd)
	view(width, height int, g theme.Glyphs) string
}

// tallModal is implemented by modals that need the whole screen (the plan, the
// wizard and its result), not just the pane area.
type tallModal interface{ tall() }

// explainer is the `?` overlay: a small carousel of plain-English cards.
type explainer struct {
	cards  []explain.Entry
	idx    int
	scroll int // first visible body row; the card scrolls when it is taller than the room
	rows   int // body rows of the current card at the last render, to bound scrolling
	room   int // body rows that fit at the last render
}

// newExplainer builds an overlay from explainer keys, skipping unknown ones.
func newExplainer(keys ...string) *explainer { return newExplainerWith(nil, keys...) }

// newExplainerWith fills {placeholders} in each card from vars.
func newExplainerWith(vars map[string]string, keys ...string) *explainer {
	e := &explainer{}
	for _, k := range keys {
		if c, ok := explain.Render(k, vars); ok {
			e.cards = append(e.cards, c)
		}
	}
	return e
}

func (e *explainer) hints() []hint {
	h := []hint{{"?/esc", "close"}}
	if e.rows > e.room && e.room > 0 {
		h = append([]hint{{"↑↓", "scroll"}}, h...)
	}
	if len(e.cards) > 1 {
		h = append([]hint{{"←→", "browse"}}, h...)
	}
	return h
}

func (e *explainer) update(k tea.KeyMsg) (modal, tea.Cmd) {
	switch k.String() {
	case "esc", "?", "q", "enter":
		return nil, nil
	case "right", "l", "tab":
		if n := len(e.cards); n > 0 {
			e.idx, e.scroll = (e.idx+1)%n, 0
		}
	case "left", "h", "shift+tab":
		if n := len(e.cards); n > 0 {
			e.idx, e.scroll = (e.idx-1+n)%n, 0
		}
	case "down", "j":
		e.scroll++ // view clamps to what actually fits; update does not need the height
	case "up", "k":
		e.scroll = max(e.scroll-1, 0)
	}
	return e, nil
}

func (e *explainer) view(width, height int, _ theme.Glyphs) string {
	if len(e.cards) == 0 {
		return ""
	}
	card := e.cards[e.idx]
	boxW := min(width-2, 76)
	inner := max(boxW-4, 10)

	counter := ""
	if len(e.cards) > 1 {
		counter = theme.Fg(theme.Dim).Render(fmt.Sprintf("  %d/%d", e.idx+1, len(e.cards)))
	}
	title := theme.Fg(theme.Mint).Bold(true).Render(card.Title) + counter
	body := renderCardBody(card.Body, inner)

	// 2 border rows, the title and its blank line. If the body is taller than
	// what is left, it scrolls and says so, rather than losing its last lines.
	room := max(height-4, 1)
	e.rows, e.room = len(body), room

	shown := body
	if len(body) > room {
		// One row is reserved for the marker, so only room-1 body rows are shown
		// and the last scroll position is len(body)-keep, not len(body)-room.
		keep := max(room-1, 1)
		e.scroll = min(e.scroll, len(body)-keep)
		shown = append([]string{}, body[e.scroll:min(e.scroll+keep, len(body))]...)
		more := len(body) - (e.scroll + keep)
		marker := theme.Fg(theme.Dim).Render("(end)")
		switch {
		case more > 0:
			marker = theme.Fg(theme.Amber).Render(fmt.Sprintf("v %d more line(s): down to scroll", more))
		case e.scroll > 0:
			marker = theme.Fg(theme.Dim).Render("(end)  up to scroll back")
		}
		shown = append(shown, marker)
	}
	rows := append([]string{title, ""}, shown...)
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(theme.Blue)).
		Padding(0, 1).
		Width(boxW - 2).
		Render(strings.Join(rows, "\n"))
}

// explainerOver shows an explainer on top of another modal and returns to it,
// untouched, when closed. The wizard uses it so `?` never loses the user's choices.
type explainerOver struct {
	inner modal
	ex    *explainer
}

func (e *explainerOver) hints() []hint { return e.ex.hints() }

func (e *explainerOver) update(k tea.KeyMsg) (modal, tea.Cmd) {
	next, cmd := e.ex.update(k)
	if next == nil {
		return e.inner, cmd
	}
	return e, cmd
}

func (e *explainerOver) view(width, height int, g theme.Glyphs) string {
	return e.ex.view(width, height, g)
}

// renderCardBody wraps explainer text to width. Prose wraps freely, but a line
// that is a shell command (two-space indent, starts with "docker") is wrapped
// only between words and joined with " \" so it can still be pasted and run.
func renderCardBody(body string, width int) []string {
	var out []string
	for _, raw := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(raw, "  ") && strings.HasPrefix(trimmed, "docker ") {
			for i, l := range wrapParts(shellWords(trimmed), width-2, width-4) {
				prefix := "  "
				if i > 0 {
					prefix = "    "
				}
				out = append(out, theme.Fg(theme.Mint).Render(prefix+l))
			}
			continue
		}
		out = append(out, strings.Split(lipgloss.NewStyle().Width(width).Render(theme.Fg(theme.Mint).Render(raw)), "\n")...)
	}
	return out
}

// shellWords splits on spaces but keeps single-quoted words whole, so quoted
// paths survive wrapping.
func shellWords(s string) []string {
	var words []string
	var cur strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '\'':
			inQuote = !inQuote
			cur.WriteRune(r)
		case r == ' ' && !inQuote:
			if cur.Len() > 0 {
				words = append(words, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		words = append(words, cur.String())
	}
	return words
}
