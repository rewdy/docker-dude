package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/rewdy/docker-dude/internal/runner"
	"github.com/rewdy/docker-dude/internal/theme"
)

// LogEntry is one user-initiated command shown in the command log.
// Routine polling never produces entries.
type LogEntry struct {
	Command  string   // copy-pasteable command line
	Parts    []string // shell-quoted argv elements; wrapping happens only between them
	OK       bool
	Duration time.Duration
	Err      string // stderr when failed
	At       time.Time
}

// entryFrom builds a log entry from a finished command.
func entryFrom(res runner.Result, at time.Time) LogEntry {
	e := LogEntry{
		Command:  res.CommandLine(),
		Parts:    res.QuotedArgs(),
		OK:       res.OK(),
		Duration: res.Duration,
		At:       at,
	}
	if !e.OK {
		e.Err = strings.TrimSpace(res.Stderr)
		if e.Err == "" && res.Err != nil {
			e.Err = res.Err.Error()
		}
	}
	return e
}

// fmtDur renders a duration compactly: 120ms, 1.2s, 1m5s.
func fmtDur(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%dms", d.Milliseconds())
	case d < time.Minute:
		return fmt.Sprintf("%.1fs", d.Seconds())
	default:
		d = d.Round(time.Second)
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	}
}

// wrapParts packs shell words into lines no wider than first (for the first
// line) and rest (for the others). Every line but the last ends in " \", so the
// wrapped command can be pasted into a shell and still run as one command.
// Words are never split; an over-long word gets a line of its own.
func wrapParts(parts []string, first, rest int) []string {
	if len(parts) == 0 {
		return []string{""}
	}
	var lines []string
	cur, limit := "", first
	for _, p := range parts {
		switch {
		case cur == "":
			cur = p
		case lipgloss.Width(cur)+1+lipgloss.Width(p)+2 > limit: // +2 for the trailing " \"
			lines = append(lines, cur+" \\")
			cur, limit = p, rest
		default:
			cur += " " + p
		}
	}
	return append(lines, cur)
}

// logView renders the newest entries last, in width x height. A failed command
// is followed by the first line of its error.
func logView(entries []LogEntry, width, height int, g theme.Glyphs) string {
	if len(entries) == 0 {
		return emptyState("no commands run yet - actions appear here as real docker commands", width, height, g)
	}
	var lines []string
	for _, e := range entries {
		lines = append(lines, entryLines(e, width)...)
	}
	if len(lines) > height {
		lines = lines[len(lines)-height:]
	}
	dots := theme.Fg(theme.Dim).Render(g.DotFill(width))
	for len(lines) < height {
		lines = append(lines, dots)
	}
	return strings.Join(lines, "\n")
}

func entryLines(e LogEntry, width int) []string {
	status, statusStyle := "ok "+fmtDur(e.Duration), theme.Fg(theme.Green)
	if !e.OK {
		status, statusStyle = "FAILED "+fmtDur(e.Duration), theme.Fg(theme.Red).Bold(true)
	}
	sw := lipgloss.Width(status)
	const prefix = 2 // "$ " or indent

	parts := e.Parts
	if len(parts) == 0 {
		parts = strings.Fields(e.Command)
	}
	wrapped := wrapParts(parts, max(width-prefix-sw-1, 8), max(width-prefix, 8))

	cmd := theme.Fg(theme.Mint)
	var out []string
	for i, w := range wrapped {
		if i == 0 {
			room := width - prefix - sw
			text := ansi.Truncate(w, max(room-1, 1), "…")
			pad := max(room-lipgloss.Width(text), 1)
			out = append(out,
				theme.Fg(theme.Blue).Render("$ ")+cmd.Render(text)+strings.Repeat(" ", pad)+statusStyle.Render(status))
			continue
		}
		out = append(out, "  "+cmd.Render(ansi.Truncate(w, max(width-prefix, 1), "…")))
	}
	if !e.OK && e.Err != "" {
		first, _, _ := strings.Cut(e.Err, "\n")
		out = append(out, theme.Fg(theme.Red).Render(ansi.Truncate("  ! "+strings.TrimSpace(first), width, "…")))
	}
	return out
}
