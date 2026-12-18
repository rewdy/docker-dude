package compose

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/rewdy/docker-dude/internal/runner"
)

// Upstream is the outcome of comparing a local image with its registry.
type Upstream int

const (
	UpstreamUnknown Upstream = iota // could not be determined
	UpstreamCurrent                 // local digest matches the registry
	UpstreamNewer                   // the registry has a different digest for the tag
)

func (u Upstream) String() string {
	return [...]string{"unknown", "current", "newer"}[u]
}

// Reason says why an upstream check was inconclusive.
type Reason int

const (
	ReasonNone        Reason = iota
	ReasonNotFound           // the registry has no such tag
	ReasonUnreachable        // network, DNS or timeout
	ReasonAuth               // credentials required or refused
	ReasonNoBuildx           // docker buildx is not installed
	ReasonNoDigest           // nothing local to compare (built, or loaded from a file)
	ReasonOther
)

func (r Reason) String() string {
	return [...]string{"", "tag not found in registry", "registry unreachable",
		"registry needs credentials", "docker buildx not installed",
		"no local digest to compare", "registry check failed"}[r]
}

// UpstreamResult is one check's answer.
type UpstreamResult struct {
	State  Upstream
	Reason Reason // set only when State is UpstreamUnknown
	Remote string // the registry's index digest, when it answered
}

// manifest is the subset of an OCI index or image manifest we compare.
type manifest struct {
	Digest    string `json:"digest"`
	Manifests []struct {
		Digest   string `json:"digest"`
		Platform struct {
			OS      string `json:"os"`
			Arch    string `json:"architecture"`
			Variant string `json:"variant"`
		} `json:"platform"`
	} `json:"manifests"`
}

// Manifest is a registry's answer for one reference, kept so that one request
// can serve every service using that reference.
type Manifest struct {
	Data   []byte // raw JSON from buildx; empty when Reason is set
	Reason Reason // why there is no data
}

// FetchManifest asks the registry for ref's manifest with
// `docker buildx imagetools inspect`. It reads only: nothing is pulled, tagged
// or removed. A failure is returned as a reason, never an error.
func FetchManifest(ctx context.Context, ex runner.Executor, ref string) Manifest {
	res := ex.Run(ctx, "buildx", "imagetools", "inspect", ref, "--format", "{{json .Manifest}}")
	if !res.OK() {
		return Manifest{Reason: classify(ctx, res)}
	}
	return Manifest{Data: []byte(res.Stdout)}
}

// Comparable reports whether an image can be compared with a registry at all.
// Built images and images with no recorded digest cannot, and must not cause a
// registry request.
func Comparable(si ServiceImage) bool {
	return si.Ref != "" && !si.Built && len(si.Digests) > 0
}

// Compare decides current vs newer for si from a fetched manifest.
func Compare(m Manifest, si ServiceImage) UpstreamResult {
	if !Comparable(si) {
		return UpstreamResult{Reason: ReasonNoDigest}
	}
	if m.Reason != ReasonNone || len(m.Data) == 0 {
		r := m.Reason
		if r == ReasonNone {
			r = ReasonOther
		}
		return UpstreamResult{Reason: r}
	}
	return compareManifest(m.Data, si)
}

// CheckUpstream fetches and compares in one step, with no caching.
func CheckUpstream(ctx context.Context, ex runner.Executor, si ServiceImage) UpstreamResult {
	if !Comparable(si) {
		return UpstreamResult{Reason: ReasonNoDigest}
	}
	return Compare(FetchManifest(ctx, ex, si.Ref), si)
}

// compareManifest decides current vs newer from a registry manifest.
func compareManifest(data []byte, si ServiceImage) UpstreamResult {
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil || m.Digest == "" {
		return UpstreamResult{Reason: ReasonOther}
	}
	local := make(map[string]bool, len(si.Digests))
	for _, d := range si.Digests {
		local[d] = true
	}
	r := UpstreamResult{Remote: m.Digest}
	if local[m.Digest] {
		r.State = UpstreamCurrent
		return r
	}
	// A single-platform pull records the platform manifest's digest, not the index's.
	for _, e := range m.Manifests {
		if platformMatches(si.Platform, e.Platform.OS, e.Platform.Arch, e.Platform.Variant) && local[e.Digest] {
			r.State = UpstreamCurrent
			return r
		}
	}
	r.State = UpstreamNewer
	return r
}

// platformMatches compares OS and architecture, and variant only when both sides state one.
func platformMatches(p Platform, os, arch, variant string) bool {
	if p.OS != os || p.Arch != arch {
		return false
	}
	return p.Variant == "" || variant == "" || p.Variant == variant
}

// classify turns a failed buildx call into a reason.
func classify(ctx context.Context, res runner.Result) Reason {
	if ctx.Err() != nil {
		return ReasonUnreachable
	}
	msg := strings.ToLower(res.Stderr + "\n" + res.Stdout)
	switch {
	case strings.Contains(msg, "unknown command"), strings.Contains(msg, "is not a docker command"),
		res.ExitCode == -1 && strings.Contains(msg, "executable file not found"):
		return ReasonNoBuildx
	case strings.Contains(msg, ": not found"), strings.Contains(msg, "manifest unknown"),
		strings.Contains(msg, "name unknown"):
		return ReasonNotFound
	case strings.Contains(msg, "unauthorized"), strings.Contains(msg, "denied"),
		strings.Contains(msg, "authentication required"), strings.Contains(msg, "401"), strings.Contains(msg, "403"):
		return ReasonAuth
	case strings.Contains(msg, "no such host"), strings.Contains(msg, "dial tcp"),
		strings.Contains(msg, "timeout"), strings.Contains(msg, "connection refused"),
		strings.Contains(msg, "failed to do request"), strings.Contains(msg, "tls"),
		strings.Contains(msg, "deadline exceeded"):
		return ReasonUnreachable
	}
	return ReasonOther
}
