package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/fresh"
	"github.com/rewdy/docker-dude/internal/theme"
)

// volFilter narrows the volumes list.
type volFilter int

const (
	filterAll volFilter = iota
	filterUnused
	filterAnonymous
	filterStack // one owning stack; which one is volumeTable.stackFilter
)

// volSort orders the volumes list.
type volSort int

const (
	sortSize volSort = iota
	sortAge
	sortName
	numSorts
)

func (s volSort) String() string { return [...]string{"size", "age", "name"}[s] }

// volRow is one volume with everything derived from the rest of the machine.
type volRow struct {
	Vol    compose.Volume
	Status compose.VolumeStatus
}

// volumeTable holds the full list and renders the filtered, sorted view of it.
// Marks are keyed by name and live here, independent of the filter, so changing
// the filter never loses them.
type volumeTable struct {
	all         []volRow
	filter      volFilter
	stackFilter string // owner shown when filter == filterStack
	sort        volSort
	marked      map[string]bool
	sel         string // selected volume name; selection follows the name, not the row
	cursor      int    // index into rows() after the last render, for navigation
	selStack    string // the stack selected in the left pane, whose volumes are marked
	now         func() time.Time
}

func newVolumeTable() *volumeTable {
	return &volumeTable{marked: map[string]bool{}, now: time.Now}
}

// setVolumes replaces the list. Marks for volumes that no longer exist are dropped.
func (t *volumeTable) setVolumes(vols []compose.Volume, stacks []compose.Stack) {
	rows := make([]volRow, len(vols))
	exists := make(map[string]bool, len(vols))
	for i, v := range vols {
		rows[i] = volRow{Vol: v, Status: compose.Classify(v, stacks)}
		exists[v.Name] = true
	}
	t.all = rows
	for name := range t.marked {
		if !exists[name] {
			delete(t.marked, name)
		}
	}
	t.clampSelection()
}

// owners lists every distinct owning stack, for cycling the stack filter.
func (t *volumeTable) owners() []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range t.all {
		if o := r.Vol.Owner; o != "" && !seen[o] {
			seen[o] = true
			out = append(out, o)
		}
	}
	sort.Strings(out)
	return out
}

func (t *volumeTable) matches(r volRow) bool {
	switch t.filter {
	case filterUnused:
		return !r.Vol.InUse()
	case filterAnonymous:
		return r.Vol.Anonymous()
	case filterStack:
		return r.Vol.Owner == t.stackFilter
	}
	return true
}

// rows returns the volumes that pass the filter, in the chosen order. Ties break
// by name so the order is stable between refreshes.
func (t *volumeTable) rows() []volRow {
	var out []volRow
	for _, r := range t.all {
		if t.matches(r) {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Vol, out[j].Vol
		switch t.sort {
		case sortAge:
			// Oldest first; an unknown age sorts last rather than first.
			switch {
			case a.Created.IsZero() != b.Created.IsZero():
				return !a.Created.IsZero()
			case !a.Created.Equal(b.Created):
				return a.Created.Before(b.Created)
			}
		case sortName:
		default:
			// Largest first; an unknown size sorts last.
			switch {
			case a.Size.Known != b.Size.Known:
				return a.Size.Known
			case a.Size.Bytes != b.Size.Bytes:
				return a.Size.Bytes > b.Size.Bytes
			}
		}
		return a.Name < b.Name
	})
	return out
}

// filterLabel names the active filter, for the title.
func (t *volumeTable) filterLabel() string {
	switch t.filter {
	case filterUnused:
		return "unused"
	case filterAnonymous:
		return "anonymous"
	case filterStack:
		return "stack " + t.stackFilter
	}
	return "all"
}

// cycleFilter advances all -> unused -> anonymous -> each stack -> all.
func (t *volumeTable) cycleFilter() {
	owners := t.owners()
	switch t.filter {
	case filterAll:
		t.filter = filterUnused
	case filterUnused:
		t.filter = filterAnonymous
	case filterAnonymous:
		if len(owners) > 0 {
			t.filter, t.stackFilter = filterStack, owners[0]
		} else {
			t.filter = filterAll
		}
	default:
		next := ""
		for i, o := range owners {
			if o == t.stackFilter && i+1 < len(owners) {
				next = owners[i+1]
			}
		}
		if next == "" {
			t.filter, t.stackFilter = filterAll, ""
		} else {
			t.stackFilter = next
		}
	}
	t.clampSelection()
}

func (t *volumeTable) cycleSort() {
	t.sort = (t.sort + 1) % numSorts
	t.clampSelection()
}

// clampSelection keeps the selection on the same volume by name when it is still
// listed, otherwise moves it to the nearest row.
func (t *volumeTable) clampSelection() {
	rows := t.rows()
	if len(rows) == 0 {
		t.sel, t.cursor = "", 0
		return
	}
	for i, r := range rows {
		if r.Vol.Name == t.sel {
			t.cursor = i
			return
		}
	}
	t.cursor = max(0, min(t.cursor, len(rows)-1))
	t.sel = rows[t.cursor].Vol.Name
}

func (t *volumeTable) move(delta int) {
	rows := t.rows()
	if len(rows) == 0 {
		return
	}
	t.clampSelection()
	t.cursor = max(0, min(t.cursor+delta, len(rows)-1))
	t.sel = rows[t.cursor].Vol.Name
}

func (t *volumeTable) selected() (volRow, bool) {
	t.clampSelection()
	for _, r := range t.rows() {
		if r.Vol.Name == t.sel {
			return r, true
		}
	}
	return volRow{}, false
}

// summarise totals the listed volumes and the listed unused ones.
func (t *volumeTable) summarise() (all, unused compose.SizeSummary) {
	rows := t.rows()
	vols := make([]compose.Volume, len(rows))
	for i, r := range rows {
		vols[i] = r.Vol
	}
	return compose.Summarise(vols)
}

// title is the pane title: what is shown, how it is filtered and sorted.
func (t *volumeTable) title() string {
	return fmt.Sprintf("VOLUMES - %s, by %s", t.filterLabel(), t.sort)
}

// summary is the line under the header: counts and totals for the listed rows.
// When every listed volume is unused the two totals are the same number, so it is
// said once; repeating it only costs room that the "N marked" count needs.
func (t *volumeTable) summary() string {
	rows := t.rows()
	all, unused := t.summarise()
	s := fmt.Sprintf("%d volume(s), %s", len(rows), all.Human())
	// "all unused" is a claim about the volumes, not about two byte totals that
	// happen to match: a 0B volume in use leaves them equal. So it is said only when
	// no listed volume is in use; otherwise, if the totals are the same figure, the
	// count of volumes in use is what is worth saying.
	inUse := 0
	for _, r := range rows {
		if r.Vol.InUse() {
			inUse++
		}
	}
	switch {
	case inUse == 0 && unused.Human() == all.Human():
		s += ", all unused"
	case unused.Human() == all.Human():
		s += fmt.Sprintf(", %d in use", inUse)
	default:
		s += ", " + unused.Human() + " unused"
	}
	if n := len(t.marked); n > 0 {
		s = fmt.Sprintf("%d marked | ", n) + s // the count the user acts on comes first
	}
	return s
}

// ---- rendering --------------------------------------------------------------

// ageText is the compact age of a volume, or "-" when unknown.
func (t *volumeTable) ageText(v compose.Volume) string {
	if v.Created.IsZero() {
		return "-"
	}
	return fresh.FormatAge(fresh.Age(v.Created, t.now()))
}

func (r volRow) statusColor() string {
	switch r.Status {
	case compose.VolInUse:
		return theme.Green
	case compose.VolUnusedStackDown:
		return theme.Amber
	case compose.VolUsageUnknown:
		return theme.Dim
	}
	return theme.Mint
}

func ownerText(v compose.Volume) string {
	if v.Owner == "" {
		return "-"
	}
	return v.Owner
}

func sizeText(v compose.Volume) string {
	if !v.Size.Known {
		return "unknown"
	}
	return v.Size.Human()
}

type volColumn struct {
	title string
	min   int
	flex  bool
	text  func(t *volumeTable, r volRow) string
}

var volColumns = []volColumn{
	{"VOLUME", 12, true, func(_ *volumeTable, r volRow) string {
		if r.Vol.Anonymous() {
			// The label leads, so a narrow column cuts the meaningless hex, not the label.
			return "(anon) " + r.Vol.ShortName()
		}
		return r.Vol.Name
	}},
	{"STATUS", 6, false, func(_ *volumeTable, r volRow) string { return r.Status.String() }},
	{"SIZE", 4, false, func(_ *volumeTable, r volRow) string { return sizeText(r.Vol) }},
	{"OWNER", 8, true, func(_ *volumeTable, r volRow) string { return ownerText(r.Vol) }},
	{"AGE", 3, false, func(t *volumeTable, r volRow) string { return t.ageText(r.Vol) }},
}

// layout picks the columns that fit: AGE, then OWNER, are dropped first. VOLUME
// and STATUS are the point of the view, and a fixed column is never truncated.
func (t *volumeTable) layout(width int, rows []volRow) (cols []volColumn, widths []int) {
	const gap, markW = 2, 2
	natural := func(c volColumn) int {
		n := max(c.min, lipgloss.Width(c.title))
		if c.flex {
			return n
		}
		for _, r := range rows {
			n = max(n, lipgloss.Width(c.text(t, r)))
		}
		return n
	}
	cols = append(cols, volColumns...)
	avail := max(width-markW, 1)
	fits := func(cs []volColumn) bool {
		need := gap * (len(cs) - 1)
		for _, c := range cs {
			need += natural(c)
		}
		return need <= avail
	}
	// Drop AGE, then OWNER, then SIZE, until what is left fits. STATUS and VOLUME
	// are the point of the view, so they are the last two standing.
	for len(cols) > 2 && !fits(cols) {
		cols = cols[:len(cols)-1]
	}

	widths = make([]int, len(cols))
	for i, c := range cols {
		widths[i] = natural(c)
	}
	// Even VOLUME and STATUS may not fit a very narrow pane. The row must still
	// never be wider than the pane, so the name (the flex column) gives way first,
	// down to a floor, and only then does STATUS get cut. A truncated STATUS ends
	// in an ellipsis; a row that spills off the screen is much worse.
	total := func() int {
		n := gap * (len(cols) - 1)
		for _, w := range widths {
			n += w
		}
		return n
	}
	const nameFloor, statusFloor = 6, 4
	// shrink takes up to `by` columns off column i, down to floor, and reports how
	// many it actually took, so a loop built on it can tell when it has run dry.
	shrink := func(i, floor, by int) int {
		take := min(by, widths[i]-floor)
		if take <= 0 {
			return 0
		}
		widths[i] -= take
		return take
	}
	for over := total() - avail; over > 0; over = total() - avail {
		switch {
		case shrink(0, nameFloor, over) > 0: // VOLUME first, down to a readable floor
		case len(cols) > 1 && shrink(1, statusFloor, over) > 0: // then STATUS
		case shrink(0, 1, over) > 0: // then VOLUME below its floor
		default:
			// Nothing left to take. Drop the last column outright; with a single
			// column left, stop: the pane is narrower than any useful row, and
			// fit() clips the line to the pane anyway.
			if len(cols) <= 1 {
				return cols, widths
			}
			cols, widths = cols[:len(cols)-1], widths[:len(widths)-1]
		}
	}
	// Spare room goes to the flex columns.
	flexN := 0
	for _, c := range cols {
		if c.flex {
			flexN++
		}
	}
	if extra := avail - total(); extra > 0 && flexN > 0 {
		for i, c := range cols {
			if c.flex {
				widths[i] += extra / flexN
			}
		}
	}
	return cols, widths
}

// view renders the summary, header and rows in width x height.
func (t *volumeTable) view(width, height int, g theme.Glyphs, focused bool) string {
	rows := t.rows()
	if len(t.all) == 0 {
		return emptyState("no volumes on this machine", width, height, g)
	}
	if len(rows) == 0 {
		return emptyState("no volumes match the "+t.filterLabel()+" filter (f to change)", width, height, g)
	}
	t.clampSelection()
	cols, widths := t.layout(width, rows)

	lines := []string{theme.Fg(theme.Dim).Render(fit(t.summary(), width))}
	head := make([]string, len(cols))
	for i, c := range cols {
		head[i] = fit(c.title, widths[i])
	}
	lines = append(lines, theme.Fg(theme.Blue).Bold(true).Render(fit("  "+strings.Join(head, "  "), width)))

	start, end := window(len(rows), t.cursor, max(height-2, 0))
	for i := start; i < end; i++ {
		lines = append(lines, t.renderRow(rows[i], cols, widths, width, i == t.cursor, focused))
	}
	dots := theme.Fg(theme.Dim).Render(g.DotFill(width))
	for len(lines) < height {
		lines = append(lines, dots)
	}
	return strings.Join(lines[:min(len(lines), max(height, 1))], "\n")
}

func (t *volumeTable) renderRow(r volRow, cols []volColumn, widths []int, width int, selected, focused bool) string {
	mark := "  "
	switch {
	case t.marked[r.Vol.Name]:
		mark = "x "
	case t.selStack != "" && r.Vol.Owner == t.selStack:
		mark = "> " // belongs to the stack selected on the left
	}
	var parts []string
	for i, c := range cols {
		text := fit(c.text(t, r), widths[i])
		style := theme.Fg(theme.Mint)
		switch c.title {
		case "STATUS":
			style = theme.Fg(r.statusColor())
		case "SIZE":
			if !r.Vol.Size.Known {
				style = theme.Fg(theme.Amber) // unknown is treated as data
			} else if r.Vol.Empty() {
				style = theme.Fg(theme.Dim)
			}
		}
		if t.marked[r.Vol.Name] {
			style = style.Bold(true)
		}
		parts = append(parts, text)
		parts[len(parts)-1] = style.Render(text)
	}
	line := lipgloss.NewStyle().Foreground(lipgloss.Color(theme.Blue)).Bold(true).Render(mark) + strings.Join(parts, "  ")
	if selected && focused {
		return lipgloss.NewStyle().Background(lipglossColor(theme.Surface)).Bold(true).Render(fit(stripStyle(line), width))
	}
	return line
}

// stripStyle returns the visible text of a styled string, so a selected row can
// be repainted in one uniform highlight.
func stripStyle(s string) string { return ansi.Strip(s) }
