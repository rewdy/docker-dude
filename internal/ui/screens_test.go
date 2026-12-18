package ui

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/runner"
)

// screenStates builds every screen the images, make-fresh and wizard flows can
// show. Each takes a model already sized and loaded, and returns it in the state.
func screenStates(t *testing.T) map[string]func(Model, *fakeImages, *fakeWipe, *fakeActions) Model {
	return map[string]func(Model, *fakeImages, *fakeWipe, *fakeActions) Model{
		"images": func(m Model, _ *fakeImages, _ *fakeWipe, _ *fakeActions) Model { return m },
		"images env banner": func(m Model, fi *fakeImages, _ *fakeWipe, _ *fakeActions) Model {
			fi.env["vylor-chat-api"] = compose.EnvProblem{Unset: []string{"GITLAB_DEPENDENCY_PROXY"}}
			return run(t, m, key("c"))
		},
		"images explainer": func(m Model, _ *fakeImages, _ *fakeWipe, _ *fakeActions) Model {
			m = selectImage(t, m, "redis")
			return run(t, m, key("?"))
		},
		"make fresh plan": func(m Model, _ *fakeImages, _ *fakeWipe, _ *fakeActions) Model {
			m = selectImage(t, m, "redis")
			return run(t, m, key("f"))
		},
		"make fresh plan with build": func(m Model, _ *fakeImages, _ *fakeWipe, _ *fakeActions) Model {
			m = run(t, m, key("F"))
			return run(t, m, key("t"))
		},
		"make fresh failed": func(m Model, _ *fakeImages, _ *fakeWipe, fa *fakeActions) Model {
			fa.stepResults = map[string]runner.Result{
				"pull redis": {ExitCode: 1, Err: errors.New("x"), Stderr: "pull access denied"},
			}
			m = selectImage(t, m, "redis")
			m = run(t, m, key("f"))
			return run(t, m, key("y"))
		},
		"make fresh refused": func(m Model, fi *fakeImages, _ *fakeWipe, _ *fakeActions) Model {
			fi.env["vylor-chat-api"] = compose.EnvProblem{Unset: []string{"GITLAB_DEPENDENCY_PROXY"}}
			return run(t, m, key("F"))
		},
		"wizard": func(m Model, _ *fakeImages, _ *fakeWipe, _ *fakeActions) Model {
			return run(t, m, key("W"))
		},
		"wizard all ticked": func(m Model, _ *fakeImages, _ *fakeWipe, _ *fakeActions) Model {
			m = run(t, m, key("W"))
			m = tick(t, m, optImages)
			m = tick(t, m, optVolumes)
			return tick(t, m, optCache)
		},
		"wizard typed prompt": func(m Model, _ *fakeImages, _ *fakeWipe, _ *fakeActions) Model {
			m = run(t, m, key("W"))
			m = tick(t, m, optVolumes)
			m = run(t, m, key("enter"))
			return typeText(t, m, "vylor")
		},
		"wizard explainer": func(m Model, _ *fakeImages, _ *fakeWipe, _ *fakeActions) Model {
			m = run(t, m, key("W"))
			return run(t, m, key("?"))
		},
		"wizard result ok": func(m Model, _ *fakeImages, _ *fakeWipe, _ *fakeActions) Model {
			m = run(t, m, key("W"))
			m = run(t, m, key("enter"))
			return run(t, m, key("y"))
		},
		"wizard result failed": func(m Model, _ *fakeImages, _ *fakeWipe, fa *fakeActions) Model {
			fa.stepResults = map[string]runner.Result{
				"pull redis": {ExitCode: 1, Err: errors.New("x"), Stderr: "pull access denied"},
			}
			m = run(t, m, key("W"))
			m = tick(t, m, optVolumes)
			m = run(t, m, key("enter"))
			m = typeText(t, m, "vylor-chat-api")
			return run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		},
	}
}

// Every screen must fit every size we claim to support: nothing may scroll the
// banner off the top or push a prompt below the bottom.
func TestEveryNewScreenFitsEverySize(t *testing.T) {
	sizes := [][2]int{{80, 24}, {120, 40}, {100, 30}, {60, 20}, {50, 18}, {40, 16}}
	for name, setup := range screenStates(t) {
		for _, sz := range sizes {
			t.Run(name+"/"+strconv.Itoa(sz[0])+"x"+strconv.Itoa(sz[1]), func(t *testing.T) {
				m, fa, fi, _ := freshHarness(t)
				fw := &fakeWipe{info: wipeInfo(true)}
				m = m.WithWipe(fw)
				m = run(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
				m = setup(m, fi, fw, fa)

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

// The background must stay fully painted on every new screen too.
func TestEveryNewScreenIsFullyPainted(t *testing.T) {
	for name, setup := range screenStates(t) {
		t.Run(name, func(t *testing.T) {
			m, fa, fi, _ := freshHarness(t)
			fw := &fakeWipe{info: wipeInfo(true)}
			m = m.WithWipe(fw)
			m = run(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
			m = setup(m, fi, fw, fa)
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

func TestNewScreensGolden(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {120, 40}} {
		suffix := strconv.Itoa(sz[0]) + "x" + strconv.Itoa(sz[1])
		for name, setup := range screenStates(t) {
			file := "screen_" + strings.ReplaceAll(name, " ", "_") + "_" + suffix
			t.Run(file, func(t *testing.T) {
				m, fa, fi, _ := freshHarness(t)
				fw := &fakeWipe{info: wipeInfo(true)}
				m = m.WithWipe(fw)
				m = run(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
				m = setup(m, fi, fw, fa)
				golden(t, file, m.View()+"\n")
			})
		}
	}
}

func TestEnvBannerNeverExceedsItsRows(t *testing.T) {
	p := compose.EnvProblem{Unset: []string{"GITLAB_DEPENDENCY_PROXY"}}
	for _, rows := range []int{1, 2, 3, 5} {
		for _, w := range []int{20, 40, 80} {
			text := p.Short()
			if rows < 2 || w < 40 {
				text = p.Tight()
			}
			out, n := envBanner(text, w, rows)
			if n > min(rows, 3) || strings.Count(out, "\n")+1 != n {
				t.Errorf("rows %d width %d: n=%d lines=%d", rows, w, n, strings.Count(out, "\n")+1)
			}
			for _, l := range strings.Split(out, "\n") {
				if lipgloss.Width(l) > w {
					t.Errorf("rows %d width %d: line is %d wide", rows, w, lipgloss.Width(l))
				}
			}
		}
	}
}

// The variable name is what the user must act on, so it has to be visible even
// when the pane has room for only one row of banner.
func TestEnvBannerKeepsTheVariableNameVisibleWhenTight(t *testing.T) {
	p := compose.EnvProblem{Unset: []string{"GITLAB_DEPENDENCY_PROXY"}}
	out, n := envBanner(p.Tight(), 40, 1)
	if n != 1 || !strings.Contains(out, "GITLAB_DEPENDENCY_PROXY") {
		t.Fatalf("n=%d out=%q", n, out)
	}
	if !strings.Contains(p.Tight(), "disabled") {
		t.Fatalf("the tight form must still say what is affected: %q", p.Tight())
	}
	if (compose.EnvProblem{}).Tight() != "" {
		t.Fatal("healthy: nothing to show")
	}
}
