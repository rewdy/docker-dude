package compose

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rewdy/docker-dude/internal/runner"
)

// PeekTimeout bounds a peek: listing a huge volume must not hang the app.
const PeekTimeout = 20 * time.Second

// PeekLimit is how many entries a peek asks for.
const PeekLimit = 200

// helperImages are tried in order. The app never pulls one: a peek must not
// reach the network.
var helperImages = []string{"busybox:latest", "alpine:latest", "alpine:3"}

// HelperImages returns the candidate helper images, in the order they are tried.
func HelperImages() []string { return append([]string(nil), helperImages...) }

// PickHelper returns the first helper image that exists locally, or "".
func PickHelper(ctx context.Context, ex runner.Executor) string {
	for _, img := range helperImages {
		if res := ex.Run(ctx, "image", "inspect", "--format", "{{.Id}}", img); res.OK() {
			return img
		}
	}
	return ""
}

// PeekEntry is one top-level entry of a volume.
type PeekEntry struct {
	Name  string
	Bytes int64
	Dir   bool
}

// Peek is the result of looking inside a volume.
type Peek struct {
	Volume  string
	Helper  string
	Command string // the exact docker command that was run, shown and logged
	Total   int64  // total size of the volume's contents, in bytes
	Entries []PeekEntry
	Empty   bool
}

// PeekError is a peek that could not be completed, with the reason in words.
type PeekError struct {
	Kind   PeekFailure
	Detail string // first line of the raw output, if any
}

// PeekFailure classifies why a peek failed.
type PeekFailure int

const (
	PeekNoHelper PeekFailure = iota // no helper image is available locally
	PeekTimedOut                    // exceeded PeekTimeout
	PeekNoVolume                    // the volume no longer exists
	PeekFailed                      // anything else
)

func (e *PeekError) Error() string { return e.Message() }

// Message is the plain-English explanation.
func (e *PeekError) Message() string {
	switch e.Kind {
	case PeekNoHelper:
		return "Peek needs a small image already on this machine: " + strings.Join(helperImages, ", ") +
			". docker-dude never pulls one for you. Pull one yourself (for example `docker pull busybox`) and try again."
	case PeekTimedOut:
		return fmt.Sprintf("Looking inside took longer than %s, so it was stopped. The volume is probably very large.", PeekTimeout)
	case PeekNoVolume:
		return "That volume no longer exists. The list will refresh."
	}
	msg := "Docker could not look inside this volume."
	if e.Detail != "" {
		msg += " " + e.Detail
	}
	return msg
}

// peekName is the unique, predictable name given to the helper container, so a
// timed-out one can be found and removed afterwards.
func peekName(volume string, now time.Time) string {
	return fmt.Sprintf("docker-dude-peek-%d", now.UnixNano())
}

// PeekArgs builds the docker argv for a peek. The volume is mounted read-only
// and the container has no network, so it can neither change the volume nor
// reach out. --rm removes it on a normal exit.
func PeekArgs(volume, helper, container string) []string {
	script := fmt.Sprintf(`cd /v && du -ak -d1 . 2>&1 | sort -rn | head -%d`, PeekLimit+1)
	return []string{
		"run", "--rm", "--name", container, "--network", "none",
		"-v", volume + ":/v:ro",
		helper, "sh", "-c", script,
	}
}

// PeekVolume lists a volume's top-level entries, largest first. Nothing in the
// volume is changed. If the helper times out it is removed by name, so no
// container is left behind.
func PeekVolume(ctx context.Context, ex runner.Executor, volume string, now func() time.Time) (Peek, runner.Result, error) {
	if now == nil {
		now = time.Now
	}
	helper := PickHelper(ctx, ex)
	if helper == "" {
		return Peek{Volume: volume}, runner.Result{}, &PeekError{Kind: PeekNoHelper}
	}
	// `docker run -v NAME` silently creates a volume that does not exist, which
	// would leave a new empty volume behind and report it as "empty". Check first.
	if res := ex.Run(ctx, "volume", "inspect", "--format", "{{.Name}}", volume); !res.OK() {
		return Peek{Volume: volume, Helper: helper}, res, &PeekError{Kind: PeekNoVolume}
	}
	name := peekName(volume, now())
	args := PeekArgs(volume, helper, name)

	pctx, cancel := context.WithTimeout(ctx, PeekTimeout)
	defer cancel()
	res := ex.Run(pctx, args...)

	if pctx.Err() != nil || res.ExitCode == -1 && strings.Contains(res.Stderr+fmt.Sprint(res.Err), "deadline") {
		// The helper may still be running; remove it by name, ignoring the result.
		ex.Run(context.Background(), "rm", "-f", name)
		return Peek{Volume: volume, Helper: helper, Command: res.CommandLine()}, res, &PeekError{Kind: PeekTimedOut}
	}
	if !res.OK() {
		ex.Run(context.Background(), "rm", "-f", name) // a failed start can leave a created container
		kind := PeekFailed
		if strings.Contains(strings.ToLower(res.Stderr), "no such volume") {
			kind = PeekNoVolume
		}
		return Peek{Volume: volume, Helper: helper, Command: res.CommandLine()}, res,
			&PeekError{Kind: kind, Detail: firstLine(res.Stderr)}
	}
	p, err := ParsePeek(res.Stdout)
	if err != nil {
		return Peek{Volume: volume, Helper: helper, Command: res.CommandLine()}, res,
			&PeekError{Kind: PeekFailed, Detail: err.Error()}
	}
	p.Volume, p.Helper, p.Command = volume, helper, res.CommandLine()
	return p, res, nil
}

// ParsePeek reads `du -ak -d1 .` output sorted largest first: lines of
// "<kilobytes>\t<path>", with "." as the total. Names with spaces are kept
// whole. Sizes are kilobytes of disk usage, so they are scaled to bytes.
func ParsePeek(out string) (Peek, error) {
	var p Peek
	sawTotal := false
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		kb, path, ok := strings.Cut(line, "\t")
		if !ok {
			return Peek{}, fmt.Errorf("unexpected output: %q", truncateStr(line, 60))
		}
		n, err := strconv.ParseInt(strings.TrimSpace(kb), 10, 64)
		if err != nil || n < 0 {
			return Peek{}, fmt.Errorf("unexpected output: %q", truncateStr(line, 60))
		}
		if path == "." {
			p.Total, sawTotal = n*1024, true
			continue
		}
		p.Entries = append(p.Entries, PeekEntry{Name: strings.TrimPrefix(path, "./"), Bytes: n * 1024})
	}
	if !sawTotal {
		return Peek{}, fmt.Errorf("the listing had no total")
	}
	sort.SliceStable(p.Entries, func(i, j int) bool { return p.Entries[i].Bytes > p.Entries[j].Bytes })
	p.Empty = len(p.Entries) == 0
	return p, nil
}

func truncateStr(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
