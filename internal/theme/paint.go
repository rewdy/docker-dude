package theme

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

const (
	reset      = "\x1b[0m"
	resetShort = "\x1b[m"
)

// bgPrefix is the escape sequence that selects the Base background in the
// current colour profile, or "" when colour is off.
func bgPrefix() string {
	if lipgloss.ColorProfile() == termenv.Ascii {
		return ""
	}
	rendered := lipgloss.NewStyle().Background(lipgloss.Color(Base)).Render("x")
	prefix, _, _ := strings.Cut(rendered, "x")
	return prefix
}

// Paint puts s on the Base background across the whole width x height screen,
// so the app reads the same on any terminal theme.
//
// Every styled segment ends with a reset that would drop the background for the
// rest of the line, so the background is re-applied after each reset. Lines are
// padded to width and the screen to height; content taller than height is left
// alone. With colour off (NO_COLOR, non-TTY) s is returned unchanged.
func Paint(s string, width, height int) string {
	prefix := bgPrefix()
	if prefix == "" {
		return s
	}
	lines := strings.Split(s, "\n")
	for len(lines) < height {
		lines = append(lines, "")
	}
	for i, l := range lines {
		l = strings.ReplaceAll(l, reset, reset+prefix)
		l = strings.ReplaceAll(l, resetShort, resetShort+prefix)
		if pad := width - lipgloss.Width(l); pad > 0 {
			l += strings.Repeat(" ", pad)
		}
		lines[i] = prefix + l + reset
	}
	return strings.Join(lines, "\n")
}
