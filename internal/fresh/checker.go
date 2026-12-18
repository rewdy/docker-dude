package fresh

import (
	"context"
	"sync"
	"time"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/runner"
)

// Defaults from the design: a cap on concurrent registry requests, a per-check
// timeout, and how long answers are kept. Failures are kept briefly so a blip
// is not held for ten minutes, but a dead registry is not hammered either.
const (
	MaxConcurrent = 4
	CheckTimeout  = 15 * time.Second
	SuccessTTL    = 10 * time.Minute
	FailureTTL    = 1 * time.Minute
)

type entry struct {
	m       compose.Manifest
	expires time.Time
}

// call is one in-flight request that other callers for the same reference join.
type call struct {
	done chan struct{}
	m    compose.Manifest
}

// Checker answers "is there a newer image upstream?" for many services without
// flooding a registry: requests are capped, de-duplicated by reference and
// cached. It never returns command results, so nothing it does can reach the
// command log.
type Checker struct {
	ex  runner.Executor
	now func() time.Time
	sem chan struct{}

	mu       sync.Mutex
	cache    map[string]entry
	inflight map[string]*call
}

// NewChecker builds a checker. now is injectable for tests.
func NewChecker(ex runner.Executor, now func() time.Time) *Checker {
	if now == nil {
		now = time.Now
	}
	return &Checker{
		ex:       ex,
		now:      now,
		sem:      make(chan struct{}, MaxConcurrent),
		cache:    map[string]entry{},
		inflight: map[string]*call{},
	}
}

// Check returns the upstream status of si. It blocks, so callers run it off the
// UI goroutine. Images that cannot be compared never cause a request.
func (c *Checker) Check(ctx context.Context, si compose.ServiceImage) compose.UpstreamResult {
	if !compose.Comparable(si) {
		return compose.Compare(compose.Manifest{}, si)
	}
	return compose.Compare(c.manifest(ctx, si.Ref), si)
}

// Cached returns an answer without any request, if one is held and fresh.
func (c *Checker) Cached(si compose.ServiceImage) (compose.UpstreamResult, bool) {
	if !compose.Comparable(si) {
		return compose.Compare(compose.Manifest{}, si), true
	}
	c.mu.Lock()
	e, ok := c.cache[si.Ref]
	c.mu.Unlock()
	if !ok || !c.now().Before(e.expires) {
		return compose.UpstreamResult{}, false
	}
	return compose.Compare(e.m, si), true
}

// Forget discards the held answer for one reference, so the next check asks the
// registry again. Used after an image is refreshed.
func (c *Checker) Forget(ref string) {
	c.mu.Lock()
	delete(c.cache, ref)
	c.mu.Unlock()
}

// Reset discards every held answer, so the next check asks the registry again.
func (c *Checker) Reset() {
	c.mu.Lock()
	c.cache = map[string]entry{}
	c.mu.Unlock()
}

func (c *Checker) manifest(ctx context.Context, ref string) compose.Manifest {
	c.mu.Lock()
	if e, ok := c.cache[ref]; ok && c.now().Before(e.expires) {
		c.mu.Unlock()
		return e.m
	}
	if cl, ok := c.inflight[ref]; ok { // join the request already under way
		c.mu.Unlock()
		select {
		case <-cl.done:
			return cl.m
		case <-ctx.Done():
			return compose.Manifest{Reason: compose.ReasonUnreachable}
		}
	}
	cl := &call{done: make(chan struct{})}
	c.inflight[ref] = cl
	c.mu.Unlock()

	cl.m = c.fetch(ctx, ref)

	c.mu.Lock()
	ttl := SuccessTTL
	if cl.m.Reason != compose.ReasonNone {
		ttl = FailureTTL
	}
	// A cancelled caller's failure says nothing about the registry; do not keep it.
	if ctx.Err() == nil {
		c.cache[ref] = entry{m: cl.m, expires: c.now().Add(ttl)}
	}
	delete(c.inflight, ref)
	c.mu.Unlock()
	close(cl.done)
	return cl.m
}

func (c *Checker) fetch(ctx context.Context, ref string) compose.Manifest {
	select {
	case c.sem <- struct{}{}:
		defer func() { <-c.sem }()
	case <-ctx.Done():
		return compose.Manifest{Reason: compose.ReasonUnreachable}
	}
	ctx, cancel := context.WithTimeout(ctx, CheckTimeout)
	defer cancel()
	return compose.FetchManifest(ctx, c.ex, ref)
}
