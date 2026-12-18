// Package compose wraps the `docker compose` CLI.
package compose

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/rewdy/docker-dude/internal/runner"
)

// MinComposeVersion is the oldest supported Compose v2 release.
const MinComposeVersion = "2.20.0"

// PreflightError is a user-facing, plain-English problem with the Docker setup.
type PreflightError struct {
	Title string // short headline
	Help  string // how to fix it
}

func (e *PreflightError) Error() string { return e.Title + ": " + e.Help }

// Preflight verifies docker is installed, the daemon is reachable and Compose
// is new enough. It returns nil when everything is fine.
func Preflight(ctx context.Context, ex runner.Executor) *PreflightError {
	if r := ex.Run(ctx, "--version"); !r.OK() {
		if r.ExitCode == -1 {
			return &PreflightError{
				Title: "Docker is not installed",
				Help:  "Install Docker Desktop (or the docker CLI) and make sure `docker` is on your PATH.",
			}
		}
		return &PreflightError{Title: "Docker CLI failed", Help: firstLine(r.Stderr)}
	}

	if r := ex.Run(ctx, "info", "--format", "{{.ServerVersion}}"); !r.OK() {
		return &PreflightError{
			Title: "Docker is not running",
			Help:  "Start Docker Desktop (or the docker daemon), then press r to retry.",
		}
	}

	r := ex.Run(ctx, "compose", "version", "--short")
	if !r.OK() {
		return &PreflightError{
			Title: "Docker Compose is not available",
			Help:  "Install the Docker Compose v2 plugin (it ships with Docker Desktop).",
		}
	}
	v := strings.TrimSpace(r.Stdout)
	if !versionAtLeast(v, MinComposeVersion) {
		return &PreflightError{
			Title: "Docker Compose is too old",
			Help:  fmt.Sprintf("Found %s, need %s or newer. Update Docker Desktop.", v, MinComposeVersion),
		}
	}
	return nil
}

// versionAtLeast compares dotted numeric versions, ignoring a leading "v" and
// any pre-release/build suffix. Unparseable input is treated as too old.
func versionAtLeast(have, want string) bool {
	h, ok1 := parseVersion(have)
	w, ok2 := parseVersion(want)
	if !ok1 || !ok2 {
		return false
	}
	for i := range w {
		if h[i] != w[i] {
			return h[i] > w[i]
		}
	}
	return true
}

func parseVersion(s string) ([3]int, bool) {
	var out [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}
