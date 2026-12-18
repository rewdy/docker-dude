package compose

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rewdy/docker-dude/internal/runner"
)

// Container is one container of a compose stack.
type Container struct {
	Service string
	Name    string
	ID      string
	Image   string // image reference as configured, e.g. nginx:alpine
	State   string // running, paused, exited, ...
	Status  string // human status, e.g. "Up 38 minutes (healthy)"
	Health  string // healthy, unhealthy, starting or ""
	Ports   string // raw, as docker prints it
	Built   bool   // service has a `build:` section (image built locally)
	OneOff  bool   // created by `compose run`

	ImageID    string // image ID the container was created from (compose label)
	WorkingDir string // stack's project directory (compose label)
}

type psEntry struct {
	ID      string `json:"ID"`
	Name    string `json:"Name"`
	Service string `json:"Service"`
	Image   string `json:"Image"`
	State   string `json:"State"`
	Status  string `json:"Status"`
	Health  string `json:"Health"`
	Ports   string `json:"Ports"`
	Labels  string `json:"Labels"`
}

// ListContainers returns all containers (any state) of the stack, with Built
// filled in from the stack's compose config. If the config cannot be read
// (e.g. files moved), containers are still returned with Built=false.
func ListContainers(ctx context.Context, ex runner.Executor, stack Stack) ([]Container, runner.Result, error) {
	res := ex.Run(ctx, "compose", "-p", stack.Name, "ps", "-a", "--format", "json")
	if !res.OK() {
		return nil, res, fmt.Errorf("compose ps failed: %s", strings.TrimSpace(res.Stderr))
	}
	cs, err := ParseContainers([]byte(res.Stdout))
	if err != nil {
		return nil, res, err
	}
	if built := builtServices(ctx, ex, stack); built != nil {
		for i := range cs {
			cs[i].Built = built[cs[i].Service]
		}
	}
	return cs, res, nil
}

// builtServices returns the set of services that declare `build:`. It returns
// nil when the config cannot be loaded.
func builtServices(ctx context.Context, ex runner.Executor, stack Stack) map[string]bool {
	if len(stack.ConfigFiles) == 0 {
		return nil
	}
	args := []string{"compose", "-p", stack.Name}
	for _, f := range stack.ConfigFiles {
		args = append(args, "-f", f)
	}
	args = append(args, "config", "--format", "json")
	res := ex.Run(ctx, args...)
	if !res.OK() {
		return nil
	}
	return ParseBuiltServices([]byte(res.Stdout))
}

// ParseBuiltServices reads `compose config --format json` and returns the
// services that have a build section. Returns nil on unparseable input.
func ParseBuiltServices(data []byte) map[string]bool {
	var cfg struct {
		Services map[string]struct {
			Build json.RawMessage `json:"build"`
		} `json:"services"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil
	}
	out := make(map[string]bool, len(cfg.Services))
	for name, s := range cfg.Services {
		out[name] = len(s.Build) > 0 && string(s.Build) != "null"
	}
	return out
}

// ParseContainers parses `docker compose ps --format json`. Compose emits one
// JSON object per line (NDJSON); a single JSON array is also accepted.
func ParseContainers(data []byte) ([]Container, error) {
	var entries []psEntry
	trimmed := strings.TrimSpace(string(data))
	switch {
	case trimmed == "":
		return nil, nil
	case strings.HasPrefix(trimmed, "["):
		if err := json.Unmarshal([]byte(trimmed), &entries); err != nil {
			return nil, fmt.Errorf("parse compose ps: %w", err)
		}
	default:
		sc := bufio.NewScanner(strings.NewReader(trimmed))
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024) // labels make lines long
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var e psEntry
			if err := json.Unmarshal([]byte(line), &e); err != nil {
				return nil, fmt.Errorf("parse compose ps: %w", err)
			}
			entries = append(entries, e)
		}
		if err := sc.Err(); err != nil {
			return nil, fmt.Errorf("parse compose ps: %w", err)
		}
	}

	out := make([]Container, 0, len(entries))
	for _, e := range entries {
		out = append(out, Container{
			Service: e.Service,
			Name:    e.Name,
			ID:      e.ID,
			Image:   e.Image,
			State:   e.State,
			Status:  e.Status,
			Health:  e.Health,
			Ports:   e.Ports,
			OneOff:  label(e.Labels, "com.docker.compose.oneoff") == "True",

			ImageID:    label(e.Labels, "com.docker.compose.image"),
			WorkingDir: label(e.Labels, "com.docker.compose.project.working_dir"),
		})
	}
	return out, nil
}

// label extracts one value from compose's comma-joined "k=v,k=v" label string.
// Values may themselves contain commas (e.g. config_files), so a value ends at
// the first comma that begins a new "key=" pair.
func label(labels, key string) string {
	prefix := key + "="
	start := 0
	for {
		i := strings.Index(labels[start:], prefix)
		if i < 0 {
			return ""
		}
		i += start
		if i == 0 || labels[i-1] == ',' {
			return strings.TrimSpace(untilNextLabel(labels[i+len(prefix):]))
		}
		start = i + len(prefix)
	}
}

// untilNextLabel returns s up to the first comma that starts a new "k=" pair.
func untilNextLabel(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] != ',' {
			continue
		}
		j := i + 1
		for j < len(s) && isKeyChar(s[j]) {
			j++
		}
		if j > i+1 && j < len(s) && s[j] == '=' {
			return s[:i]
		}
	}
	return s
}

func isKeyChar(c byte) bool {
	return c == '.' || c == '-' || c == '_' || c == '/' ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}
