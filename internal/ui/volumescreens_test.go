package ui

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/compose"
)

type volScreen func(t *testing.T, m Model, fp *fakePeeker, fr *fakeRemover) Model

// volumeScreens builds every screen the volumes view can show.
func volumeScreens() map[string]volScreen {
	return map[string]volScreen{
		"list": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			return run(t, m, key("v"))
		},
		"list focused": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			return run(t, m, key("enter"))
		},
		"filtered unused": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			return run(t, m, key("f"))
		},
		"filtered stack": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			for range 3 {
				m = run(t, m, key("f"))
			}
			return m
		},
		"sorted by age": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			return run(t, m, key("o"))
		},
		"marked": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			m = run(t, m, key("enter"))
			return run(t, m, key("a"))
		},
		"degraded": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m.volSrc.(*fakeVolumes).source = compose.SourceDegraded
			return run(t, m, key("v"))
		},
		"explainer": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			m = selectVolume(t, m, "vscode")
			return run(t, m, key("?"))
		},
		"peek": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			m = selectVolume(t, m, "vscode")
			return run(t, m, key("p"))
		},
		"peek empty": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			m = selectVolume(t, m, "web_empty")
			return run(t, m, key("p"))
		},
		"peek no helper": func(t *testing.T, m Model, fp *fakePeeker, _ *fakeRemover) Model {
			fp.errs["vscode"] = &compose.PeekError{Kind: compose.PeekNoHelper}
			m = run(t, m, key("v"))
			m = selectVolume(t, m, "vscode")
			return run(t, m, key("p"))
		},
		"confirm keypress": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			m = selectVolume(t, m, "web_empty")
			return run(t, m, key("d"))
		},
		"confirm name": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			m = selectVolume(t, m, "vscode")
			m = run(t, m, key("d"))
			return typed(t, m, "vsc")
		},
		"confirm count": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			m = run(t, m, key("enter"))
			m = run(t, m, key("a"))
			m = run(t, m, key("d"))
			return typed(t, m, "7")
		},
		"confirm mismatch": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			m = selectVolume(t, m, "vscode")
			m = run(t, m, key("d"))
			m = typed(t, m, "wrong")
			return run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		},
		"result ok": func(t *testing.T, m Model, _ *fakePeeker, _ *fakeRemover) Model {
			m = run(t, m, key("v"))
			m = selectVolume(t, m, "web_empty")
			m = run(t, m, key("d"))
			return run(t, m, key("y"))
		},
		"result partial": func(t *testing.T, m Model, _ *fakePeeker, fr *fakeRemover) Model {
			fr.outcomes["litellm_postgres-data"] = compose.Skipped
			fr.reasons["litellm_postgres-data"] = "It is in use by a container now, so it was left alone."
			fr.outcomes["web_empty"] = compose.Failed
			fr.reasons["web_empty"] = "Docker could not remove it."
			m = run(t, m, key("v"))
			m = run(t, m, key("enter"))
			m = run(t, m, key("a"))
			m = run(t, m, key("d"))
			m = typed(t, m, "7")
			return run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		},
	}
}

func screenHarness(t *testing.T) (Model, *fakePeeker, *fakeRemover) {
	t.Helper()
	m, fp, fv := peekHarness(t)
	_ = fv
	fr := &fakeRemover{outcomes: map[string]compose.RemoveOutcome{}, reasons: map[string]string{}}
	return m.WithRemover(fr), fp, fr
}

func slug(s string) string { return strings.ReplaceAll(s, " ", "_") }

var volSizes = [][2]int{{80, 24}, {120, 40}, {100, 30}, {60, 20}, {50, 18}, {40, 16}}

// No screen may overflow, in any state, at any size we support.
func TestEveryVolumeScreenFitsEverySize(t *testing.T) {
	for name, build := range volumeScreens() {
		for _, sz := range volSizes {
			t.Run(name+"/"+strconv.Itoa(sz[0])+"x"+strconv.Itoa(sz[1]), func(t *testing.T) {
				m, fp, fr := screenHarness(t)
				m = run(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
				m = build(t, m, fp, fr)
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

func TestEveryVolumeScreenIsFullyPainted(t *testing.T) {
	for name, build := range volumeScreens() {
		t.Run(name, func(t *testing.T) {
			m, fp, fr := screenHarness(t)
			m = run(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
			m = build(t, m, fp, fr)
			trueColour(t)
			lines := strings.Split(m.View(), "\n")
			if len(lines) != 30 {
				t.Fatalf("%d lines, want exactly the terminal height", len(lines))
			}
			for i, l := range lines {
				if w := lipgloss.Width(l); w != 100 {
					t.Errorf("line %d is %d wide, want 100", i, w)
				}
				if !strings.HasPrefix(l, baseBG) {
					t.Errorf("line %d does not start on the background", i)
				}
				body := strings.TrimSuffix(l, "\x1b[0m")
				if strings.Contains(strings.ReplaceAll(body, "\x1b[0m"+baseBG, ""), "\x1b[0m") {
					t.Errorf("line %d drops the background mid-line: %q", i, l)
				}
			}
		})
	}
}

// A destructive prompt must be on screen at every size, with its volume list shrunk.
func TestDeletionPromptsStayOnScreenAtEverySize(t *testing.T) {
	prompts := map[string]string{
		"confirm name":  `Type its name "vscode"`,
		"confirm count": "Type the number of volumes (7)",
	}
	for name, want := range prompts {
		for _, sz := range volSizes {
			m, fp, fr := screenHarness(t)
			m = run(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			m = volumeScreens()[name](t, m, fp, fr)
			v := flatten(m.View())
			if !strings.Contains(v, want) && !strings.Contains(v, want[:min(len(want), 22)]) {
				t.Errorf("%s at %dx%d: the prompt %q is not visible:\n%s", name, sz[0], sz[1], want, m.View())
			}
			if !strings.Contains(v, "> ") {
				t.Errorf("%s at %dx%d: the input line is not visible", name, sz[0], sz[1])
			}
		}
	}
}

func TestVolumeScreensGolden(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {120, 40}} {
		suffix := strconv.Itoa(sz[0]) + "x" + strconv.Itoa(sz[1])
		for name, build := range volumeScreens() {
			file := "screen_volumes_" + slug(name) + "_" + suffix
			t.Run(file, func(t *testing.T) {
				m, fp, fr := screenHarness(t)
				m = run(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
				m = build(t, m, fp, fr)
				golden(t, file, m.View()+"\n")
			})
		}
	}
}

var _ = errors.New
