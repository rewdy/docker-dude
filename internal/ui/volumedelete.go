package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/theme"
)

// ---- marking ----------------------------------------------------------------

// markReason explains why a volume cannot be marked.
func markReason(r volRow) string {
	switch {
	case r.Vol.InUse():
		return r.Vol.Name + " is in use by a container, so it cannot be deleted. Remove that container first."
	case !r.Vol.UsageKnown:
		return r.Vol.Name + ": Docker did not say whether it is in use, so it is not offered for deletion."
	}
	return ""
}

// toggleMark marks or unmarks the selected volume. A volume in use is refused,
// with the reason, and never marked.
func (t *volumeTable) toggleMark() string {
	r, ok := t.selected()
	if !ok {
		return "No volume is selected."
	}
	if t.marked[r.Vol.Name] {
		delete(t.marked, r.Vol.Name)
		return ""
	}
	if why := markReason(r); why != "" {
		return why
	}
	t.marked[r.Vol.Name] = true
	return ""
}

// markAllUnused marks every listed volume that can be deleted. It returns how
// many it marked.
func (t *volumeTable) markAllUnused() int {
	n := 0
	for _, r := range t.rows() {
		if markReason(r) == "" && !t.marked[r.Vol.Name] {
			t.marked[r.Vol.Name] = true
			n++
		}
	}
	return n
}

func (t *volumeTable) clearMarks() int {
	n := len(t.marked)
	t.marked = map[string]bool{}
	return n
}

// hiddenMarks counts marked volumes the current filter is hiding. They stay
// marked, but are not part of what a delete acts on.
func (t *volumeTable) hiddenMarks() int {
	listed := map[string]bool{}
	for _, r := range t.rows() {
		listed[r.Vol.Name] = true
	}
	n := 0
	for name := range t.marked {
		if !listed[name] {
			n++
		}
	}
	return n
}

// ---- the delete target ------------------------------------------------------

// deleteTarget is what a delete would act on: the marked volumes that are
// listed, otherwise the selected volume. ok is false when there is nothing to
// delete, with why saying so.
type deleteTarget struct {
	rows []volRow
	why  string // set when rows is empty
}

// target resolves the delete target. Marked volumes that a filter hides are not
// in it: the user must never delete something they cannot see.
func (t *volumeTable) target() deleteTarget {
	var marked []volRow
	for _, r := range t.rows() {
		if t.marked[r.Vol.Name] {
			marked = append(marked, r)
		}
	}
	if len(marked) > 0 {
		return deleteTarget{rows: marked}
	}
	if hidden := t.hiddenMarks(); hidden > 0 {
		return deleteTarget{why: fmt.Sprintf("%d marked volume(s) are hidden by the %s filter. Change the filter to see them, or clear the marks.", hidden, t.filterLabel())}
	}
	r, ok := t.selected()
	if !ok {
		return deleteTarget{why: "No volume is selected."}
	}
	if why := markReason(r); why != "" {
		return deleteTarget{why: why}
	}
	return deleteTarget{rows: []volRow{r}}
}

func (d deleteTarget) volumes() []compose.Volume {
	out := make([]compose.Volume, len(d.rows))
	for i, r := range d.rows {
		out[i] = r.Vol
	}
	return out
}

// ---- confirmation tier ------------------------------------------------------

// Tier is how much the user must do to confirm a deletion.
type Tier int

const (
	TierKeypress Tier = iota // every volume is empty: one key
	TierName                 // one volume holding data: its exact name
	TierCount                // several volumes, any holding data: how many
)

func (t Tier) String() string { return [...]string{"keypress", "name", "count"}[t] }

// holdsData reports whether deleting the volume could lose something. An
// unknown size counts as data: guessing "empty" is the dangerous direction.
func holdsData(v compose.Volume) bool { return !v.Empty() }

// tierFor scales confirmation to the data at risk.
func tierFor(vols []compose.Volume) Tier {
	anyData := false
	for _, v := range vols {
		anyData = anyData || holdsData(v)
	}
	switch {
	case !anyData:
		return TierKeypress
	case len(vols) == 1:
		return TierName
	}
	return TierCount
}

// downStacks names the owner stacks of volumes that are unused because their
// stack is down: the case where deleting loses a stopped project's data.
func downStacks(rows []volRow) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range rows {
		if r.Status == compose.VolUnusedStackDown && r.Vol.Owner != "" && !seen[r.Vol.Owner] {
			seen[r.Vol.Owner] = true
			out = append(out, r.Vol.Owner)
		}
	}
	sort.Strings(out)
	return out
}

// ---- the confirmation modal --------------------------------------------------

// volumeConfirm is the deletion prompt. The list of volumes is what shrinks on a
// short terminal; the warning and the prompt never do.
type volumeConfirm struct {
	rows          []volRow
	tier          Tier
	answer        string // what must be typed for TierName and TierCount
	typed         string
	mismatch      bool
	onYes         func(rows []volRow) tea.Cmd
	window        listWindow // long target lists are paged
	hidden        int        // entries not visible at the last render
	promptVisible bool       // set false when the prompt cannot fit
}

func newVolumeConfirm(rows []volRow, onYes func([]volRow) tea.Cmd) *volumeConfirm {
	vols := make([]compose.Volume, len(rows))
	for i, r := range rows {
		vols[i] = r.Vol
	}
	c := &volumeConfirm{rows: rows, tier: tierFor(vols), onYes: onYes, promptVisible: true}
	switch c.tier {
	case TierName:
		c.answer = rows[0].Vol.Name
	case TierCount:
		c.answer = strconv.Itoa(len(rows))
	}
	return c
}

func (c *volumeConfirm) tall() {}

func (c *volumeConfirm) hints() []hint {
	h := []hint{}
	if c.hidden > 0 {
		h = append(h, hint{"↑↓", "scroll"})
	}
	if c.tier == TierKeypress {
		return append(h, hint{"y", "delete"}, hint{"n/esc", "cancel"})
	}
	return append(h, hint{"enter", "confirm"}, hint{"ctrl+u", "clear"}, hint{"esc", "cancel"})
}

func (c *volumeConfirm) update(k tea.KeyMsg) (modal, tea.Cmd) {
	if k.String() == "esc" {
		return nil, nil
	}
	switch k.String() {
	case "up":
		c.window.move(-1)
		return c, nil
	case "down":
		c.window.move(1)
		return c, nil
	}
	if c.tier == TierKeypress {
		switch k.String() {
		case "y":
			if c.promptVisible {
				return nil, c.onYes(c.rows)
			}
		case "n":
			return nil, nil
		case "j":
			c.window.move(1)
		case "k":
			c.window.move(-1)
		}
		return c, nil
	}
	switch k.Type {
	case tea.KeyEnter:
		if c.typed == c.answer && c.promptVisible {
			return nil, c.onYes(c.rows)
		}
		c.mismatch = true
	case tea.KeyBackspace:
		if _, size := utf8.DecodeLastRuneInString(c.typed); size > 0 {
			c.typed = c.typed[:len(c.typed)-size]
		}
		c.mismatch = false
	case tea.KeyCtrlU:
		c.typed, c.mismatch = "", false
	case tea.KeyRunes:
		c.typed += string(k.Runes)
		c.mismatch = false
	case tea.KeySpace:
		c.typed += " "
		c.mismatch = false
	}
	return c, nil
}

func (c *volumeConfirm) total() compose.SizeSummary {
	vols := make([]compose.Volume, len(c.rows))
	for i, r := range c.rows {
		vols[i] = r.Vol
	}
	all, _ := compose.Summarise(vols)
	return all
}

func (c *volumeConfirm) view(width, height int, _ theme.Glyphs) string {
	boxW := min(width-2, 100)
	inner := max(boxW-4, 24)
	accent := theme.Amber
	if c.tier != TierKeypress {
		accent = theme.Red
	}

	title := "Delete 1 volume?"
	if len(c.rows) > 1 {
		title = fmt.Sprintf("Delete %d volumes?", len(c.rows))
	}
	head := []string{
		theme.Fg(accent).Bold(true).Render(title),
		theme.Fg(theme.Mint).Render("This frees " + c.total().Human() + " and cannot be undone."),
		"",
	}

	var list []string
	for _, r := range c.rows {
		owner := ""
		if r.Vol.Owner != "" {
			owner = "  (" + r.Vol.Owner + ")"
		}
		line := fmt.Sprintf("  %s  %s%s", r.Vol.ShortName(), sizeText(r.Vol), owner)
		color := theme.Mint
		if holdsData(r.Vol) {
			color = theme.Amber
		}
		list = append(list, theme.Fg(color).Render(truncate(line, inner)))
	}

	var tail []string
	if stacks := downStacks(c.rows); len(stacks) > 0 {
		tail = append(tail, "", theme.Fg(theme.Amber).Render(
			"Belongs to a stack that is down: "+strings.Join(stacks, ", ")+". Starting it again will begin empty."))
	}
	tail = append(tail, "")
	switch c.tier {
	case TierKeypress:
		tail = append(tail, theme.Fg(theme.Green).Render("Every volume listed is empty, so nothing is lost."))
	case TierName:
		tail = append(tail,
			theme.Fg(theme.Mint).Render(fmt.Sprintf("This volume holds data. Type its name %q to confirm:", c.answer)),
			theme.Fg(theme.Red).Bold(true).Render("> "+c.typed+"_"))
	case TierCount:
		tail = append(tail,
			theme.Fg(theme.Mint).Render(fmt.Sprintf("At least one of these holds data. Type the number of volumes (%s) to confirm:", c.answer)),
			theme.Fg(theme.Red).Bold(true).Render("> "+c.typed+"_"))
	}
	if c.mismatch {
		tail = append(tail, theme.Fg(theme.Red).Render("That doesn't match. Nothing was deleted."))
	}

	rows, hidden, tailFits := pagedRowsW(head, list, tail, inner, max(height-2, 1), &c.window)
	c.hidden, c.promptVisible = hidden, tailFits
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(accent)).
		Padding(0, 1).
		Width(boxW - 2).
		Render(strings.Join(rows, "\n"))
}
