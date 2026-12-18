package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rewdy/docker-dude/internal/runner"
)

// ServiceImage is what one service of a stack is running, from local facts only.
type ServiceImage struct {
	Service string
	Ref     string // image reference as configured, e.g. nginx:alpine
	Built   bool   // built from a Dockerfile rather than pulled

	// Running container, when there is one.
	Container   string
	State       string
	ContainerID string // image ID the container was created from
	OneOff      bool

	// The image the reference points to now ("" when it is not on disk).
	ImageID  string
	Size     int64
	Created  time.Time
	Platform Platform
	Digests  []string // local repo digests (sha256:...) for pulled images
}

// Platform identifies an image's OS and architecture.
type Platform struct{ OS, Arch, Variant string }

func (p Platform) String() string {
	s := p.OS + "/" + p.Arch
	if p.Variant != "" {
		s += "/" + p.Variant
	}
	return s
}

// Local reports whether the reference resolves to an image on disk.
func (s ServiceImage) Local() bool { return s.ImageID != "" }

// RecreateNeeded reports whether the running container was created from an
// image that is no longer the one its reference points to: the image was updated
// after the container started, so restarting will not switch to it.
func (s ServiceImage) RecreateNeeded() bool {
	return s.ContainerID != "" && s.ImageID != "" && s.ContainerID != s.ImageID
}

type inspected struct {
	ID          string   `json:"Id"`
	RepoTags    []string `json:"RepoTags"`
	RepoDigests []string `json:"RepoDigests"`
	Created     string   `json:"Created"`
	Size        int64    `json:"Size"`
	OS          string   `json:"Os"`
	Arch        string   `json:"Architecture"`
	Variant     string   `json:"Variant"`
}

// ParseInspect parses `docker image inspect` output (a JSON array) into a map
// keyed by every tag the image carries, so lookups work with the exact reference
// a compose file uses.
func ParseInspect(data []byte) (map[string]inspected, error) {
	if strings.TrimSpace(string(data)) == "" {
		return map[string]inspected{}, nil
	}
	var list []inspected
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("parse image inspect: %w", err)
	}
	out := make(map[string]inspected, len(list))
	for _, it := range list {
		for _, tag := range it.RepoTags {
			out[tag] = it
		}
	}
	return out, nil
}

// normalizeRef gives a reference its implicit ":latest" so it can be matched
// against RepoTags, which always carry a tag.
func normalizeRef(ref string) string {
	if ref == "" || strings.Contains(ref, "@") {
		return ref
	}
	last := ref
	if i := strings.LastIndex(ref, "/"); i >= 0 {
		last = ref[i+1:]
	}
	if !strings.Contains(last, ":") {
		return ref + ":latest"
	}
	return ref
}

// Digests returns the sha256 digests from RepoDigests entries ("repo@sha256:x").
func digestsOf(repoDigests []string) []string {
	var out []string
	for _, rd := range repoDigests {
		if _, d, ok := strings.Cut(rd, "@"); ok {
			out = append(out, d)
		}
	}
	return out
}

// ValidRef reports whether ref can be a real image reference: not empty, not
// starting with "/" (a registry prefix that resolved to nothing, as when a
// variable is unset), and without whitespace.
func ValidRef(ref string) bool {
	return ref != "" && !strings.HasPrefix(ref, "/") && !strings.ContainsAny(ref, " \t\n")
}

// ImageRefs returns the image reference of every service, from
// `compose config --format json`, and which of them are built.
func ImageRefs(ctx context.Context, ex runner.Executor, s Stack) (refs map[string]string, built map[string]bool, res runner.Result, err error) {
	res = ex.Run(ctx, s.Args("config", "--format", "json")...)
	if !res.OK() {
		return nil, nil, res, fmt.Errorf("compose config failed: %s", firstLine(res.Stderr))
	}
	refs, built, err = ParseConfigImages([]byte(res.Stdout))
	return refs, built, res, err
}

// ParseConfigImages reads `compose config --format json`: service -> image
// reference, and the set of services with a build section. A built service
// without an explicit image gets compose's default name "<project>-<service>".
func ParseConfigImages(data []byte) (refs map[string]string, built map[string]bool, err error) {
	var cfg struct {
		Name     string `json:"name"`
		Services map[string]struct {
			Image string          `json:"image"`
			Build json.RawMessage `json:"build"`
		} `json:"services"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, nil, fmt.Errorf("parse compose config: %w", err)
	}
	refs = make(map[string]string, len(cfg.Services))
	built = make(map[string]bool, len(cfg.Services))
	for name, svc := range cfg.Services {
		isBuilt := len(svc.Build) > 0 && string(svc.Build) != "null"
		built[name] = isBuilt
		ref := svc.Image
		if ref == "" && isBuilt {
			ref = cfg.Name + "-" + name
		}
		refs[name] = ref
	}
	return refs, built, nil
}

// InspectImages inspects the references on disk. A reference that is missing
// makes docker exit 1 while still printing the ones it found, so a non-zero exit
// with parseable output is not an error.
func InspectImages(ctx context.Context, ex runner.Executor, refs []string) (map[string]inspected, runner.Result, error) {
	if len(refs) == 0 {
		return map[string]inspected{}, runner.Result{}, nil
	}
	args := append([]string{"image", "inspect"}, refs...)
	res := ex.Run(ctx, args...)
	out, err := ParseInspect([]byte(res.Stdout))
	if err != nil {
		return nil, res, err
	}
	if !res.OK() && len(out) == 0 && !strings.Contains(res.Stderr, "No such image") {
		return nil, res, fmt.Errorf("image inspect failed: %s", firstLine(res.Stderr))
	}
	return out, res, nil
}

// ListImages assembles each service's image facts from local state only: the
// stack's config (reference, built), the images on disk, and its containers.
func ListImages(ctx context.Context, ex runner.Executor, s Stack, containers []Container) ([]ServiceImage, error) {
	refs, built, _, err := ImageRefs(ctx, ex, s)
	if err != nil {
		return nil, err
	}

	var list []string
	seen := map[string]bool{}
	for _, r := range refs {
		if n := normalizeRef(r); ValidRef(r) && !seen[n] {
			seen[n] = true
			list = append(list, r)
		}
	}
	sort.Strings(list)
	found, _, err := InspectImages(ctx, ex, list)
	if err != nil {
		return nil, err
	}

	byService := map[string]Container{}
	for _, c := range containers {
		if c.OneOff {
			continue // not part of the stack proper; one-offs can't be targeted by service
		}
		byService[c.Service] = c
	}

	names := make([]string, 0, len(refs))
	for n := range refs {
		names = append(names, n)
	}
	sort.Strings(names)

	out := make([]ServiceImage, 0, len(names))
	for _, name := range names {
		si := ServiceImage{Service: name, Ref: refs[name], Built: built[name]}
		if c, ok := byService[name]; ok {
			si.Container, si.State, si.ContainerID = c.Name, c.State, c.ImageID
		}
		if it, ok := found[normalizeRef(si.Ref)]; ok {
			si.ImageID, si.Size = it.ID, it.Size
			si.Created, _ = time.Parse(time.RFC3339Nano, it.Created)
			si.Platform = Platform{OS: it.OS, Arch: it.Arch, Variant: it.Variant}
			si.Digests = digestsOf(it.RepoDigests)
		}
		out = append(out, si)
	}
	return out, nil
}
