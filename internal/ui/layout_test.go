package ui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/runner"
)

// sized boots a model with data loaded at the given terminal size.
func sized(t *testing.T, w, h int) Model {
	t.Helper()
	m, _, _ := withActions(t)
	return run(t, m, tea.WindowSizeMsg{Width: w, Height: h})
}

func TestFullScreenGolden(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {120, 40}} {
		name := strconv.Itoa(sz[0]) + "x" + strconv.Itoa(sz[1])
		t.Run(name, func(t *testing.T) {
			m := sized(t, sz[0], sz[1])
			m = run(t, m, ActionDoneMsg{Result: runner.Result{
				Args:     []string{"docker", "compose", "-p", "vylor-chat-api", "restart", "redis"},
				Duration: 1200 * time.Millisecond,
			}})
			golden(t, "screen_"+name, m.View()+"\n")
		})
	}
}

// The screen must never exceed the terminal, in any state, at any size we
// claim to support. Overflow scrolls the banner off the top in a real terminal.
func TestScreenFitsEveryStateAndSize(t *testing.T) {
	sizes := [][2]int{{80, 24}, {120, 40}, {100, 30}, {60, 20}, {40, 16}}

	states := map[string]func(Model) Model{
		"browse": func(m Model) Model { return m },
		"containers focused": func(m Model) Model {
			return run(t, m, key("tab"))
		},
		"explainer": func(m Model) Model { return run(t, m, key("?")) },
		"down preview": func(m Model) Model {
			return run(t, m, key("d"))
		},
		"volume prompt": func(m Model) Model {
			return run(t, m, key("D"))
		},
		"notice": func(m Model) Model {
			return run(t, m, key("s")) // stacks pane: guidance notice
		},
	}
	for name, setup := range states {
		for _, sz := range sizes {
			t.Run(name+"/"+strconv.Itoa(sz[0])+"x"+strconv.Itoa(sz[1]), func(t *testing.T) {
				m := sized(t, sz[0], sz[1])
				m = setup(m)
				lines := strings.Split(m.View(), "\n")
				if len(lines) > sz[1] {
					t.Errorf("%d lines overflow a %d-row terminal", len(lines), sz[1])
				}
				for i, l := range lines {
					if w := lipgloss.Width(l); w > sz[0] {
						t.Errorf("line %d is %d wide (terminal %d): %q", i, w, sz[0], l)
					}
				}
			})
		}
	}
}

func TestResizeReflowsLiveWithoutLosingState(t *testing.T) {
	m := sized(t, 120, 40)
	m = run(t, m, key("tab"))
	m = run(t, m, key("down"))
	sel, focus := m.table.sel, m.focus

	wide := m.View()
	m = run(t, m, tea.WindowSizeMsg{Width: 70, Height: 22})
	narrow := m.View()

	if wide == narrow {
		t.Fatal("resize did not change the render")
	}
	if m.table.sel != sel || m.focus != focus {
		t.Fatalf("resize lost state: sel %d->%d focus %v->%v", sel, m.table.sel, focus, m.focus)
	}
	if strings.Contains(narrow, "795ceedc3457") {
		t.Errorf("container id should drop at 70 columns:\n%s", narrow)
	}
	if !strings.Contains(wide, "795ceedc3457") {
		t.Errorf("container id should show at 120 columns:\n%s", wide)
	}
}

func TestBannerCollapsesInNarrowTerminal(t *testing.T) {
	m := sized(t, 40, 16)
	v := m.View()
	if strings.Contains(v, `/ _  / _ \`) {
		t.Errorf("full banner should collapse below 49 columns:\n%s", v)
	}
	if !strings.Contains(v, "docker dude") {
		t.Errorf("collapsed title missing:\n%s", v)
	}
}

func TestEveryRegionPresentOnFullScreen(t *testing.T) {
	m := sized(t, 100, 30)
	v := m.View()
	for _, want := range []string{
		"STACKS", "CONTAINERS - vylor-chat-api", "LOG", // pane and section titles
		"vylor-chat-api", "redis", // data
		"restart", "explain", "quit", // hint bar
	} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
}
