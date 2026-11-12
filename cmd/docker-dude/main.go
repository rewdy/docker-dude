package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"docker-dude/internal/ui"
)

func main() {
	if _, err := tea.NewProgram(ui.Default(), tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
