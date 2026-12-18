package ui

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/runner"
	"github.com/rewdy/docker-dude/internal/theme"
)

// TestE2ERealDocker drives the real model against the real docker CLI. It only
// runs when DD_E2E_STACK names a throwaway compose project that is already up
// (two services: web and cache). Every action first asserts the selection is
// that project, so a developer's other stacks are never touched.
//
//	docker compose -f /tmp/dd-e2e/compose.yaml up -d
//	DD_E2E_STACK=dd-e2e go test ./internal/ui -run E2E -v
func TestE2ERealDocker(t *testing.T) {
	stack := os.Getenv("DD_E2E_STACK")
	if stack == "" {
		t.Skip("set DD_E2E_STACK to a throwaway compose project to run")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker not installed")
	}
	plain(t)

	ex := runner.Docker{}
	// Real docker, fake clock: the test drives refreshes itself, and a real
	// self-rescheduling tick would keep run() looping forever.
	m := New(ComposeBackend{Ex: ex}, &fakeClock{}, theme.Unicode).WithActions(ComposeActions{Ex: ex})
	m.width, m.height = 120, 40
	m = run(t, m, m.Init()())

	// Select the throwaway stack, refusing to continue if it is not found.
	for range len(m.stacks.stacks) {
		if m.stacks.selectedName() == stack {
			break
		}
		m = run(t, m, key("down"))
	}
	safe := func(step string) {
		t.Helper()
		if got := m.stacks.selectedName(); got != stack {
			t.Fatalf("%s: SAFETY STOP: selected %q, not %q", step, got, stack)
		}
	}
	safe("select")

	// Browse: both services listed, running, ports compacted.
	v := m.View()
	for _, want := range []string{"CONTAINERS - " + stack, "web", "cache", "nginx:alpine", "18080>80", "running"} {
		if !strings.Contains(v, want) {
			t.Fatalf("browse: missing %q:\n%s", want, v)
		}
	}
	t.Logf("browse ok:\n%s", v)

	state := func(svc string) string {
		for _, c := range m.table.rows {
			if c.Service == svc {
				return c.State
			}
		}
		return "(absent)"
	}
	pick := func(svc string) {
		t.Helper()
		safe("pick " + svc)
		if m.focus != paneContainers {
			m = run(t, m, key("tab"))
		}
		for range len(m.table.rows) {
			if c, _ := m.table.selected(); c.Service == svc {
				return
			}
			m = run(t, m, key("down"))
		}
		t.Fatalf("service %q not found", svc)
	}

	// Pause then unpause one service.
	pick("cache")
	safe("pause")
	m = run(t, m, key("p"))
	if got := state("cache"); got != "paused" {
		t.Fatalf("after pause, cache is %q", got)
	}
	safe("unpause")
	m = run(t, m, key("p"))
	if got := state("cache"); got != "running" {
		t.Fatalf("after unpause, cache is %q", got)
	}

	// Restart one service.
	safe("restart")
	m = run(t, m, key("r"))
	if got := state("cache"); got != "running" {
		t.Fatalf("after restart, cache is %q", got)
	}

	// Shell probe succeeds against a real container.
	pick("web")
	safe("shell probe")
	nm, cmd := m.Update(key("s"))
	m = nm.(Model)
	msg := cmd()
	check, ok := msg.(shellCheckMsg)
	if !ok || !check.res.OK() {
		t.Fatalf("shell probe failed: %T %+v", msg, msg)
	}
	// Not fed back into the model: that would hand the test's terminal to a real shell.
	if got := check.res.CommandLine(); !strings.Contains(got, "exec -T web") {
		t.Fatalf("probe ran the wrong command: %s", got)
	}

	// Down: preview, cancel (nothing changes), preview again, confirm.
	m = run(t, m, key("tab")) // back to stacks pane
	safe("down preview")
	m = run(t, m, key("d"))
	if m.modal == nil || !strings.Contains(m.View(), "Down "+stack+"?") {
		t.Fatalf("preview not shown:\n%s", m.View())
	}
	for _, want := range []string{"Container " + stack + "-web-1", "Container " + stack + "-cache-1", "Volumes are kept"} {
		if !strings.Contains(m.View(), want) {
			t.Errorf("preview missing %q:\n%s", want, m.View())
		}
	}
	m = run(t, m, key("esc"))
	if state("web") != "running" {
		t.Fatal("cancelling the preview changed state")
	}

	safe("down confirm")
	m = run(t, m, key("d"))
	m = run(t, m, key("y"))
	m = run(t, m, tickMsg{}) // pick up the new state

	for _, s := range m.stacks.stacks {
		if s.Name == stack && s.Running > 0 {
			t.Fatalf("stack still has %d running after down", s.Running)
		}
	}

	var cmds []string
	for _, e := range m.log {
		cmds = append(cmds, e.Command)
	}
	log := strings.Join(cmds, "\n")
	for _, want := range []string{"pause cache", "unpause cache", "restart cache", "down --dry-run", "-p " + stack + " down"} {
		if !strings.Contains(log, want) {
			t.Errorf("command log missing %q:\n%s", want, log)
		}
	}
	for _, e := range m.log {
		if !e.OK {
			t.Errorf("unexpected failure in log: %+v", e)
		}
	}
	t.Logf("command log:\n%s", log)
	_ = tea.Quit
}
