package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/rewdy/docker-dude/internal/compose"
)

func trueColour(t *testing.T) {
	t.Helper()
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
}

const baseBG = "\x1b[48;2;11;31;51m"

// Every screen the app can show must fill the terminal edge to edge on the
// theme background, with nothing falling back to the user's own colours.
func TestEveryScreenIsFullyPainted(t *testing.T) {
	screens := map[string]func(Model) Model{
		"browse":    func(m Model) Model { return m },
		"explainer": func(m Model) Model { return run(t, m, key("?")) },
		"down":      func(m Model) Model { return run(t, m, key("d")) },
		"volumes":   func(m Model) Model { return run(t, m, key("D")) },
		"notice":    func(m Model) Model { return run(t, m, key("s")) },
	}
	for name, setup := range screens {
		t.Run(name, func(t *testing.T) {
			m := sized(t, 100, 30)
			m = setup(m)
			trueColour(t) // sized() forces no colour; switch on after setup
			lines := strings.Split(m.View(), "\n")

			if len(lines) != 30 {
				t.Fatalf("%d lines, want exactly the terminal height", len(lines))
			}
			for i, l := range lines {
				if w := lipgloss.Width(l); w != 100 {
					t.Errorf("line %d is %d wide, want 100", i, w)
				}
				if !strings.HasPrefix(l, baseBG) {
					t.Errorf("line %d does not start on the background: %q", i, l)
				}
				// Within a line, no segment may end in a reset that is not
				// followed by the background (the final one ends the line).
				body := strings.TrimSuffix(l, "\x1b[0m")
				if strings.Contains(strings.ReplaceAll(body, "\x1b[0m"+baseBG, ""), "\x1b[0m") {
					t.Errorf("line %d drops the background mid-line: %q", i, l)
				}
			}
		})
	}
}

func TestPreflightErrorScreenIsPainted(t *testing.T) {
	be := newBackend()
	be.preflight = &compose.PreflightError{Title: "Docker is not running", Help: "start it"}
	m, _ := boot(t, be)
	m.width, m.height = 90, 26
	trueColour(t)

	lines := strings.Split(m.View(), "\n")
	if len(lines) != 26 {
		t.Fatalf("%d lines, want 26", len(lines))
	}
	for i, l := range lines {
		if !strings.HasPrefix(l, baseBG) || lipgloss.Width(l) != 90 {
			t.Fatalf("line %d not painted edge to edge: width %d", i, lipgloss.Width(l))
		}
	}
}

func TestSelectedRowKeepsItsOwnHighlightOnTheBackground(t *testing.T) {
	m := sized(t, 100, 30)
	trueColour(t)
	surface := "48;2;18;48;77" // Surface = #12304D
	if !strings.Contains(m.View(), surface) {
		t.Fatal("the selection highlight must still be visible against the background")
	}
}

func TestNoColourScreenIsUnchanged(t *testing.T) {
	m := sized(t, 100, 30) // sized() renders with colour off
	v := m.View()
	if strings.Contains(v, "\x1b[") {
		t.Fatalf("NO_COLOR output must carry no escapes")
	}
	if len(strings.Split(v, "\n")) > 30 {
		t.Fatal("overflow")
	}
}
