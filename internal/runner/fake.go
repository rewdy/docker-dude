package runner

import (
	"context"
	"strings"
	"sync"
)

// Fake is an Executor for tests. It records calls and returns canned results
// keyed by the space-joined args.
type Fake struct {
	mu      sync.Mutex
	Results map[string]Result
	Calls   [][]string
}

// Run records the call and returns the canned result, or a failure if none is set.
func (f *Fake) Run(_ context.Context, args ...string) Result {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, append([]string(nil), args...))
	key := strings.Join(args, " ")
	r, ok := f.Results[key]
	if !ok {
		return Result{Args: append([]string{"docker"}, args...), ExitCode: 127, Stderr: "no canned result for: " + key}
	}
	r.Args = append([]string{"docker"}, args...)
	return r
}
