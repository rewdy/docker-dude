package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/rewdy/docker-dude/internal/runner"
)

// Stack is one compose project as reported by `docker compose ls`.
type Stack struct {
	Name        string
	Status      string   // raw, e.g. "running(4)" or "running(2), exited(1)"
	ConfigFiles []string // compose files, in merge order
	Running     int      // count of running containers parsed from Status
	ProjectDir  string   // working directory recorded on its containers; "" until known
}

type lsEntry struct {
	Name        string `json:"Name"`
	Status      string `json:"Status"`
	ConfigFiles string `json:"ConfigFiles"`
}

// ListStacks returns all compose projects, including stopped ones.
func ListStacks(ctx context.Context, ex runner.Executor) ([]Stack, runner.Result, error) {
	res := ex.Run(ctx, "compose", "ls", "-a", "--format", "json")
	if !res.OK() {
		return nil, res, fmt.Errorf("compose ls failed: %s", strings.TrimSpace(res.Stderr))
	}
	stacks, err := ParseStacks([]byte(res.Stdout))
	return stacks, res, err
}

// ParseStacks parses `docker compose ls --format json` output.
func ParseStacks(data []byte) ([]Stack, error) {
	if strings.TrimSpace(string(data)) == "" {
		return nil, nil
	}
	var entries []lsEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("parse compose ls: %w", err)
	}
	out := make([]Stack, 0, len(entries))
	for _, e := range entries {
		s := Stack{Name: e.Name, Status: e.Status, Running: runningCount(e.Status)}
		if e.ConfigFiles != "" {
			s.ConfigFiles = strings.Split(e.ConfigFiles, ",")
		}
		out = append(out, s)
	}
	return out, nil
}

// runningCount extracts N from "running(N)" within a status like
// "running(2), exited(1)". Returns 0 when there is no running part.
func runningCount(status string) int {
	for part := range strings.SplitSeq(status, ",") {
		part = strings.TrimSpace(part)
		rest, ok := strings.CutPrefix(part, "running(")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSuffix(rest, ")"))
		if err == nil {
			return n
		}
	}
	return 0
}
