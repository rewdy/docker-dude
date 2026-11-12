// Package runner executes docker CLI commands and records exactly what ran.
package runner

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// Result is the outcome of one command.
type Result struct {
	Args     []string // full argv, including the leading "docker"
	Stdout   string
	Stderr   string
	ExitCode int
	Duration time.Duration
	Err      error // non-nil when the command could not start or exited non-zero
}

// QuotedArgs returns each argv element shell-quoted where needed.
func (r Result) QuotedArgs() []string {
	parts := make([]string, len(r.Args))
	for i, a := range r.Args {
		parts[i] = quote(a)
	}
	return parts
}

// CommandLine returns the argv as a copy-pasteable shell string.
func (r Result) CommandLine() string {
	return strings.Join(r.QuotedArgs(), " ")
}

// OK reports whether the command ran and exited 0.
func (r Result) OK() bool { return r.Err == nil && r.ExitCode == 0 }

// Executor runs a command. args excludes the binary name ("docker").
type Executor interface {
	Run(ctx context.Context, args ...string) Result
}

// Docker runs the real docker binary.
type Docker struct {
	Bin string // defaults to "docker"
}

func (d Docker) bin() string {
	if d.Bin == "" {
		return "docker"
	}
	return d.Bin
}

// Run executes `docker <args...>` and captures output, exit code and duration.
func (d Docker) Run(ctx context.Context, args ...string) Result {
	cmd := exec.CommandContext(ctx, d.bin(), args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb

	start := time.Now()
	err := cmd.Run()
	res := Result{
		Args:     append([]string{d.bin()}, args...),
		Stdout:   out.String(),
		Stderr:   errb.String(),
		Duration: time.Since(start),
		Err:      err,
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		res.ExitCode = ee.ExitCode()
	} else if err != nil {
		res.ExitCode = -1 // failed to start
	}
	return res
}

// quote shell-quotes an argument only when needed.
func quote(s string) string {
	if s == "" {
		return "''"
	}
	if !strings.ContainsAny(s, " \t\n'\"\\$`!*?[]{}()<>|&;#~") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
