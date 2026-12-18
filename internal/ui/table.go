package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/theme"
)

// column is one table column. Lower prio is dropped last; hide order on narrow
// widths is highest prio first (container id goes first).
type column struct {
	title string
	prio  int
	min   int // minimum useful width
	flex  bool
	text  func(compose.Container) string
}

var columns = []column{
	{"SERVICE", 0, 8, true, func(c compose.Container) string { return c.Service }},
	{"IMAGE", 1, 12, true, displayImage},
	{"STATE", 2, 7, false, func(c compose.Container) string { return stateText(c) }},
	{"PORTS", 3, 10, true, func(c compose.Container) string { return compactPorts(c.Ports) }},
	{"ID", 4, 12, false, func(c compose.Container) string { return c.ID }},
}

func stateText(c compose.Container) string {
	s := c.State
	if c.Health != "" && c.Health != "healthy" {
		s += " (" + c.Health + ")"
	}
	if c.OneOff {
		s += " [run]"
	}
	return s
}

// containersTable renders a stack's containers.
type containersTable struct {
	rows []compose.Container
	sel  int
}

func (t *containersTable) setRows(next []compose.Container) {
	prev := ""
	if t.sel >= 0 && t.sel < len(t.rows) {
		prev = t.rows[t.sel].Name
	}
	t.rows = next
	if prev != "" {
		for i, c := range next {
			if c.Name == prev {
				t.sel = i
				return
			}
		}
	}
	t.sel = max(0, min(t.sel, len(next)-1))
}

func (t *containersTable) selected() (compose.Container, bool) {
	if t.sel < 0 || t.sel >= len(t.rows) {
		return compose.Container{}, false
	}
	return t.rows[t.sel], true
}

func (t *containersTable) move(delta int) {
	if len(t.rows) == 0 {
		return
	}
	t.sel = max(0, min(t.sel+delta, len(t.rows)-1))
}

// layout picks the visible columns for width, dropping the highest-prio-number
// columns first, and returns their widths. Two spaces separate columns.
//
// Spare width first lets fixed columns (state, id) grow to fit their content so
// markers like "[run]" and "(unhealthy)" are never truncated, then is shared
// among flex columns.
func layout(width int, rows []compose.Container) (cols []column, widths []int) {
	const gap = 2
	const fixedCap = 20 // a runaway state string must not evict other columns

	// Fixed columns (state, id) are never truncated: their minimum is their
	// content width, so a column that would not fit is dropped instead of cut
	// ("runnin..." hides the [run] marker).
	minW := func(c column) int {
		if c.flex {
			return c.min
		}
		n := max(c.min, lipgloss.Width(c.title))
		for _, r := range rows {
			n = max(n, lipgloss.Width(c.text(r)))
		}
		return min(n, max(fixedCap, c.min))
	}

	cols = append(cols, columns...)
	for len(cols) > 1 {
		need := gap * (len(cols) - 1)
		for _, c := range cols {
			need += minW(c)
		}
		if need <= width {
			break
		}
		cols = cols[:len(cols)-1] // columns are ordered by prio; drop the last
	}
	widths = make([]int, len(cols))
	used := gap * (len(cols) - 1)
	flexN := 0
	for i, c := range cols {
		widths[i] = minW(c)
		used += widths[i]
		if c.flex {
			flexN++
		}
	}
	// Spare width is shared among the flex columns.
	if extra := max(width-used, 0); flexN > 0 {
		for i, c := range cols {
			if c.flex {
				widths[i] += extra / flexN
			}
		}
	}
	return cols, widths
}

// view renders header + rows in width x height.
func (t *containersTable) view(width, height int, g theme.Glyphs, focused bool) string {
	if len(t.rows) == 0 {
		return emptyState("no containers in this stack", width, height, g)
	}
	cols, widths := layout(width, t.rows)
	lines := make([]string, 0, height)
	lines = append(lines, theme.Fg(theme.Blue).Bold(true).Render(joinCells(cols, widths, func(c column) string { return c.title })))

	start, end := window(len(t.rows), t.sel, max(height-1, 0))
	for i := start; i < end; i++ {
		c := t.rows[i]
		line := joinCells(cols, widths, func(col column) string { return col.text(c) })
		lines = append(lines, t.styleRow(c, line, width, i == t.sel, focused))
	}
	dots := theme.Fg(theme.Dim).Render(g.DotFill(width))
	for len(lines) < height {
		lines = append(lines, dots)
	}
	return strings.Join(lines[:min(len(lines), max(height, 1))], "\n")
}

func (t *containersTable) styleRow(c compose.Container, line string, width int, selected, focused bool) string {
	fg := theme.Mint
	switch {
	case c.State == "running" && (c.Health == "" || c.Health == "healthy"):
		fg = theme.Green
	case c.State == "paused" || c.Health == "starting":
		fg = theme.Amber
	case c.State == "exited" || c.State == "dead" || c.Health == "unhealthy":
		fg = theme.Red
	}
	style := theme.Fg(fg)
	if selected && focused {
		style = style.Background(lipglossColor(theme.Surface)).Bold(true)
	} else if selected {
		style = style.Bold(true)
	}
	return style.Render(fit(line, width))
}

func joinCells(cols []column, widths []int, get func(column) string) string {
	cells := make([]string, len(cols))
	for i, c := range cols {
		cells[i] = fit(get(c), widths[i])
	}
	return strings.Join(cells, "  ")
}

func lipglossColor(hex string) lipgloss.Color { return lipgloss.Color(hex) }
