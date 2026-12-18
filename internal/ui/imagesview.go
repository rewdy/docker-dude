package ui

import (
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/fresh"
	"github.com/rewdy/docker-dude/internal/theme"
)

// imageRow is one service in the images view: its local facts plus whatever the
// registry has said so far.
type imageRow struct {
	Image    compose.ServiceImage
	Upstream compose.UpstreamResult
	Checked  bool // an upstream answer (even "unknown") has arrived
	Pending  bool // a registry request is under way
}

func (r imageRow) facts() fresh.Facts {
	return fresh.Facts{Image: r.Image, Upstream: r.Upstream, Checked: r.Checked}
}

func (r imageRow) status() fresh.Status { return fresh.Derive(r.facts()) }

// imagesTable renders a stack's images with a selection cursor.
type imagesTable struct {
	rows []imageRow
	sel  int
	now  func() time.Time
}

func (t *imagesTable) setRows(next []imageRow) {
	prev := ""
	if t.sel >= 0 && t.sel < len(t.rows) {
		prev = t.rows[t.sel].Image.Service
	}
	t.rows = next
	if prev != "" {
		for i, r := range next {
			if r.Image.Service == prev {
				t.sel = i
				return
			}
		}
	}
	t.sel = max(0, min(t.sel, len(next)-1))
}

func (t *imagesTable) selected() (imageRow, bool) {
	if t.sel < 0 || t.sel >= len(t.rows) {
		return imageRow{}, false
	}
	return t.rows[t.sel], true
}

func (t *imagesTable) move(delta int) {
	if len(t.rows) == 0 {
		return
	}
	t.sel = max(0, min(t.sel+delta, len(t.rows)-1))
}

// statusText is the wording in the STATUS column. A pending row says so until
// the registry answers, and a recreate flag is never hidden by it.
func (r imageRow) statusText() string {
	if r.Pending && !r.Checked && r.status() == fresh.Unknown {
		return "checking..."
	}
	return r.status().String()
}

func (r imageRow) statusColor(now time.Time) string {
	switch r.status() {
	case fresh.Current:
		return theme.Green
	case fresh.Newer, fresh.RecreateNeeded:
		return theme.Amber
	case fresh.NotOnDisk:
		return theme.Red
	case fresh.BuiltLocally:
		return theme.Blue
	}
	if fresh.AgeCaution(r.facts(), now) {
		return theme.Amber
	}
	return theme.Dim
}

type imgColumn struct {
	title string
	prio  int // columns are dropped from the highest prio number down
	min   int
	flex  bool
	text  func(r imageRow, now time.Time) string
}

var imageColumns = []imgColumn{
	{"SERVICE", 0, 8, true, func(r imageRow, _ time.Time) string { return r.Image.Service }},
	{"STATUS", 1, 8, false, func(r imageRow, _ time.Time) string { return r.statusText() }},
	{"AGE", 2, 3, false, func(r imageRow, now time.Time) string {
		return fresh.FormatAge(fresh.Age(r.Image.Created, now))
	}},
	{"IMAGE", 3, 12, true, func(r imageRow, _ time.Time) string { return shortImage(r.Image.Ref) }},
	{"SIZE", 4, 6, false, func(r imageRow, _ time.Time) string { return humanSize(r.Image.Size) }},
}

// humanSize renders bytes as "62.7MB"; zero (unknown) reads "-".
func humanSize(n int64) string {
	const k = 1000.0
	f := float64(n)
	switch {
	case n <= 0:
		return "-"
	case f < k:
		return strconv.FormatInt(n, 10) + "B"
	case f < k*k:
		return trim1(f/k) + "kB"
	case f < k*k*k:
		return trim1(f/(k*k)) + "MB"
	default:
		return trim1(f/(k*k*k)) + "GB"
	}
}

func trim1(f float64) string {
	s := strconv.FormatFloat(f, 'f', 1, 64)
	return strings.TrimSuffix(s, ".0")
}

// layoutImages picks the visible columns for width. STATUS and AGE are the point
// of this view, so SIZE goes first, then IMAGE; a fixed column is never
// truncated, it is dropped instead.
func layoutImages(width int, rows []imageRow, now time.Time) (cols []imgColumn, widths []int) {
	const gap = 2
	natural := func(c imgColumn) int {
		n := max(c.min, lipgloss.Width(c.title))
		if c.flex {
			return n
		}
		for _, r := range rows {
			n = max(n, lipgloss.Width(c.text(r, now)))
		}
		return n
	}
	cols = append(cols, imageColumns...)
	for len(cols) > 1 {
		need := gap * (len(cols) - 1)
		for _, c := range cols {
			need += natural(c)
		}
		if need <= width {
			break
		}
		cols = cols[:len(cols)-1]
	}
	widths = make([]int, len(cols))
	used := gap * (len(cols) - 1)
	flexN := 0
	for i, c := range cols {
		widths[i] = natural(c)
		used += widths[i]
		if c.flex {
			flexN++
		}
	}
	if extra := max(width-used, 0); flexN > 0 {
		for i, c := range cols {
			if c.flex {
				widths[i] += extra / flexN
			}
		}
	}
	return cols, widths
}

// view renders the header and rows in width x height.
func (t *imagesTable) view(width, height int, g theme.Glyphs, focused bool) string {
	if len(t.rows) == 0 {
		return emptyState("no images to show for this stack", width, height, g)
	}
	now := time.Now()
	if t.now != nil {
		now = t.now()
	}
	cols, widths := layoutImages(width, t.rows, now)

	cells := func(get func(imgColumn) string) string {
		out := make([]string, len(cols))
		for i, c := range cols {
			out[i] = fit(get(c), widths[i])
		}
		return strings.Join(out, "  ")
	}

	lines := []string{theme.Fg(theme.Blue).Bold(true).Render(cells(func(c imgColumn) string { return c.title }))}
	start, end := window(len(t.rows), t.sel, max(height-1, 0))
	for i := start; i < end; i++ {
		r := t.rows[i]
		var parts []string
		for ci, c := range cols {
			text := fit(c.text(r, now), widths[ci])
			style := theme.Fg(theme.Mint)
			if c.title == "STATUS" {
				style = theme.Fg(r.statusColor(now))
			}
			if c.title == "AGE" && fresh.AgeCaution(r.facts(), now) {
				style = theme.Fg(theme.Amber)
			}
			if i == t.sel && focused {
				style = style.Background(lipglossColor(theme.Surface)).Bold(true)
			} else if i == t.sel {
				style = style.Bold(true)
			}
			parts = append(parts, style.Render(text))
		}
		sep := "  "
		if i == t.sel && focused {
			sep = lipgloss.NewStyle().Background(lipglossColor(theme.Surface)).Render("  ")
		}
		lines = append(lines, strings.Join(parts, sep))
	}
	dots := theme.Fg(theme.Dim).Render(g.DotFill(width))
	for len(lines) < height {
		lines = append(lines, dots)
	}
	return strings.Join(lines[:min(len(lines), max(height, 1))], "\n")
}
