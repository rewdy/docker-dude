package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/theme"
)

func TestPlanModalPagesEveryCommand(t *testing.T) {
	plan := compose.Plan{Stack: compose.Stack{Name: "stack"}}
	for i := range 12 {
		svc := fmt.Sprintf("svc%d", i)
		plan.Steps = append(plan.Steps, compose.Step{
			Kind: compose.StepPull, Service: svc,
			Args: []string{"compose", "-p", "stack", "pull", svc}, Note: "fetch " + svc,
		})
	}
	p := newPlanModal(plan, nil, func(compose.Plan) tea.Cmd { return nil })
	p.view(80, 12, theme.Unicode)
	if p.hidden <= 0 {
		t.Fatal("a long plan should say how many commands are hidden")
	}
	for range 20 {
		_, _ = p.update(tea.KeyMsg{Type: tea.KeyDown})
	}
	if !strings.Contains(flatten(p.view(80, 12, theme.Unicode)), "svc11") {
		t.Fatalf("the last command cannot be reached:\n%s", p.view(80, 12, theme.Unicode))
	}
}
