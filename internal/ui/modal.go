package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"docker-dude/internal/explain"
	"docker-dude/internal/theme"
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
	cards []explain.Entry
	idx   int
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
			e.idx = (e.idx + 1) % n
		}
	case "left", "h", "shift+tab":
		if n := len(e.cards); n > 0 {
			e.idx = (e.idx - 1 + n) % n
		}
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
	wrap := lipgloss.NewStyle().Width(inner)
	body := lipgloss.JoinVertical(lipgloss.Left,
		theme.Fg(theme.Mint).Bold(true).Render(card.Title)+counter,
		"",
		wrap.Render(theme.Fg(theme.Mint).Render(card.Body)),
	)
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(theme.Blue)).
		Padding(0, 1).
		Width(boxW - 2).
		Render(body)

	// No padding: overlay() draws only the card's rows, so the panes stay visible below it.
	lines := strings.Split(box, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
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
