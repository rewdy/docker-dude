package main

import (
	"fmt"
	"os"
	"runtime/debug"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/ui"
)

// version is set at build time with -ldflags "-X main.version=...".
// Builds without it (go build, go install) fall back to the module version.
var version = ""

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-v", "-version", "--version", "version":
			fmt.Println("docker-dude", buildVersion())
			return
		}
	}
	if _, err := tea.NewProgram(ui.Default(), tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
