package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/theme"
)

func TestDownConfirmationsFitEverySize(t *testing.T) {
	preview := compose.Preview{
		Remove: []compose.Item{{Kind: "Container", Name: "web-1"}, {Kind: "Network", Name: "shared"}},
		Kept:   []compose.Item{{Kind: "Network", Name: "outside"}},
		Reasons: map[compose.Item]string{
			{Kind: "Network", Name: "outside"}: "still in use by something outside this stack",
		},
	}
	for _, withVolumes := range []bool{false, true} {
		for _, size := range [][2]int{{80, 24}, {120, 40}, {100, 30}, {60, 20}, {50, 18}, {40, 16}} {
			width, height := size[0], size[1]
			c := downConfirm("stack", preview, withVolumes, func() tea.Cmd { return nil })
			rendered := c.view(width, height, theme.Unicode)
			lines := strings.Split(rendered, "\n")
			if len(lines) > height {
				t.Errorf("volumes=%v %dx%d: %d lines", withVolumes, width, height, len(lines))
			}
			for i, l := range lines {
				if w := lipgloss.Width(l); w > width {
					t.Errorf("volumes=%v %dx%d: line %d is %d wide", withVolumes, width, height, i, w)
				}
			}
			flat := flatten(rendered)
			if !strings.Contains(flat, "Down stack?") && !strings.Contains(flat, "AND DELETE its volumes?") {
				t.Errorf("volumes=%v %dx%d: title missing:\n%s", withVolumes, width, height, rendered)
			}
			if withVolumes && !strings.Contains(flat, `Type "stack" to confirm:`) {
				t.Errorf("%dx%d: typed prompt clipped:\n%s", width, height, rendered)
			}
		}
	}
}
