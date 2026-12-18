package compose

import (
	"context"
	"maps"
	"os/exec"
	"strings"
	"testing"

	"github.com/rewdy/docker-dude/internal/runner"
)

func ok(out string) runner.Result { return runner.Result{Stdout: out} }

func fail(code int) runner.Result { return runner.Result{ExitCode: code, Stderr: "boom\nmore"} }

func fakeWith(m map[string]runner.Result) *runner.Fake { return &runner.Fake{Results: m} }

func TestPreflight(t *testing.T) {
	healthy := map[string]runner.Result{
		"--version":                        ok("Docker version 29"),
		"info --format {{.ServerVersion}}": ok("29.9.2"),
		"compose version --short":          ok("5.6.1\n"),
	}
	with := func(key string, r runner.Result) map[string]runner.Result {
		m := map[string]runner.Result{}
		maps.Copy(m, healthy)
		m[key] = r
		return m
	}

	cases := []struct {
		name  string
		res   map[string]runner.Result
		title string // empty means no error
	}{
		{"healthy", healthy, ""},
		{"docker missing", with("--version", fail(-1)), "Docker is not installed"},
		{"cli broken", with("--version", fail(1)), "Docker CLI failed"},
		{"daemon down", with("info --format {{.ServerVersion}}", fail(1)), "Docker is not running"},
		{"no compose", with("compose version --short", fail(1)), "Docker Compose is not available"},
		{"compose old", with("compose version --short", ok("2.19.9")), "Docker Compose is too old"},
		{"compose v-prefixed ok", with("compose version --short", ok("v2.20.0")), ""},
		{"compose garbage", with("compose version --short", ok("dev")), "Docker Compose is too old"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := Preflight(context.Background(), fakeWith(c.res))
			if c.title == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || err.Title != c.title {
				t.Fatalf("got %+v want title %q", err, c.title)
			}
			if err.Help == "" {
				t.Fatal("help must explain how to fix it")
			}
		})
	}
}

// Real docker binary, unreachable daemon: same failure as a stopped Docker.
func TestPreflightDaemonDownReal(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker not installed")
	}
	t.Setenv("DOCKER_HOST", "unix:///nonexistent/docker.sock")
	err := Preflight(context.Background(), runner.Docker{})
	if err == nil || err.Title != "Docker is not running" {
		t.Fatalf("got %+v", err)
	}
	t.Logf("shown to user: %s", err)
}

func TestCLIFailureShowsFirstLineOnly(t *testing.T) {
	res := map[string]runner.Result{"--version": fail(1)}
	err := Preflight(context.Background(), fakeWith(res))
	if err == nil || strings.Contains(err.Help, "more") {
		t.Fatalf("expected first line only, got %+v", err)
	}
}

func TestVersionAtLeast(t *testing.T) {
	cases := []struct {
		have, want string
		ok         bool
	}{
		{"2.20.0", "2.20.0", true},
		{"2.20.1", "2.20.0", true},
		{"2.19.9", "2.20.0", false},
		{"5.6.1", "2.20.0", true},
		{"v2.21.0-desktop.1", "2.20.0", true},
		{"2.20", "2.20.0", true},
		{"", "2.20.0", false},
		{"abc", "2.20.0", false},
	}
	for _, c := range cases {
		if got := versionAtLeast(c.have, c.want); got != c.ok {
			t.Errorf("versionAtLeast(%q,%q)=%v want %v", c.have, c.want, got, c.ok)
		}
	}
}
