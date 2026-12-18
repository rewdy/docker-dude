package compose

import (
	"context"
	"sort"
	"strings"

	"github.com/rewdy/docker-dude/internal/runner"
)

// Wipe is what the fresh-start wizard has been asked to throw away.
type Wipe struct {
	Images     bool // remove the stack's images
	Volumes    bool // delete the stack's named volumes
	BuildCache bool // clear the machine-wide build cache
	Start      bool // bring the stack back up afterwards
}

// Destructive reports whether the wipe deletes anything beyond containers.
func (w Wipe) Destructive() bool { return w.Images || w.Volumes || w.BuildCache }

// Kept is an image the wipe leaves alone, with the reason.
type Kept struct {
	Ref    string
	Reason string
}

// UsedElsewhere finds, for each image ID, the containers outside this stack that
// use it. Such an image is kept: removing it would pull it out from under
// another project.
//
// The stack's own containers are recognised by the compose project label rather
// than by name, so a similarly named container of another project is not
// mistaken for this stack's.
func UsedElsewhere(ctx context.Context, ex runner.Executor, stack string, images []ServiceImage) map[string][]string {
	out := map[string][]string{}
	seen := map[string]bool{}
	for _, img := range images {
		if !img.Local() || seen[img.ImageID] {
			continue
		}
		seen[img.ImageID] = true
		res := ex.Run(ctx, "ps", "-a", "--filter", "ancestor="+img.ImageID, "--format",
			`{{.Names}}|{{.Label "com.docker.compose.project"}}`)
		if !res.OK() {
			// If this cannot be determined, assume the image is shared: keeping
			// an image is safe, deleting one that is in use is not.
			out[img.ImageID] = []string{"(could not check)"}
			continue
		}
		for line := range strings.SplitSeq(strings.TrimSpace(res.Stdout), "\n") {
			name, project, _ := strings.Cut(strings.TrimSpace(line), "|")
			if name != "" && project != stack {
				out[img.ImageID] = append(out[img.ImageID], name)
			}
		}
	}
	return out
}

// FreshStart builds the wizard's plan, in this order:
//
//  1. remove the stack's containers (and volumes if ticked)
//  2. remove its images that nothing else uses
//  3. clear the build cache
//  4. fetch fresh images (pull, or build --pull)
//  5. start the stack
//
// Steps 4 and 5 appear only when Start is ticked; there is no point fetching an
// image for a stack that will stay down. All commands carry the stack's files,
// which the caller captured before step 1, because the stack leaves the stack
// list once its containers are gone.
//
// The returned Kept lists images skipped because something else uses them.
func FreshStart(s Stack, images []ServiceImage, w Wipe, elsewhere map[string][]string) (Plan, []Kept) {
	p := Plan{Stack: s, Skipped: map[string]string{}}

	down := []string{}
	note := "stop and remove the containers and networks"
	if w.Volumes {
		down = append(down, "-v")
		note = "stop and remove the containers, networks AND volumes"
	}
	p.Steps = append(p.Steps, Step{StepDown, "", s.Args("down", down...), note})

	var kept []Kept
	if w.Images {
		seen := map[string]bool{}
		refs := make([]ServiceImage, 0, len(images))
		refs = append(refs, images...)
		sort.Slice(refs, func(i, j int) bool { return refs[i].Service < refs[j].Service })
		for _, img := range refs {
			if !img.Local() || !ValidRef(img.Ref) || seen[img.ImageID] {
				continue
			}
			seen[img.ImageID] = true
			if users := elsewhere[img.ImageID]; len(users) > 0 {
				kept = append(kept, Kept{img.Ref, "in use by " + strings.Join(users, ", ")})
				continue
			}
			p.Steps = append(p.Steps, Step{StepRmImage, img.Service,
				[]string{"image", "rm", img.Ref}, "remove the image " + img.Ref})
		}
	}

	if w.BuildCache {
		p.Steps = append(p.Steps, Step{StepPrune, "",
			[]string{"builder", "prune", "-f"}, "clear the build cache (shared by every project)"})
	}

	if w.Start {
		fresh := MakeFresh(s, wipedImages(images, w), nil, false)
		for _, st := range fresh.Steps {
			if st.Kind == StepUp {
				continue // replaced by a single `up -d` below
			}
			p.Steps = append(p.Steps, st)
		}
		p.Steps = append(p.Steps, Step{StepUp, "", s.Args("up", "-d"), "start the stack again"})
	}
	return p, kept
}

// wipedImages describes the images as they will be after the earlier steps: with
// containers gone nothing is running, so no per-service recreate is planned.
func wipedImages(images []ServiceImage, w Wipe) []ServiceImage {
	out := make([]ServiceImage, len(images))
	for i, img := range images {
		img.State = "" // the down step removes every container
		out[i] = img
	}
	return out
}

// WipePreview asks compose what `down` would remove, with the stack's files so
// it resolves the same project the real run will. Volumes are included only when
// the wizard has them ticked. It reads only (--dry-run).
func WipePreview(ctx context.Context, ex runner.Executor, s Stack, withVolumes bool) (Preview, runner.Result) {
	extra := []string{}
	if withVolumes {
		extra = append(extra, "-v")
	}
	extra = append(extra, "--dry-run")
	res := ex.Run(ctx, s.Args("down", extra...)...)
	p := ParsePreview(res.Stdout + "\n" + res.Stderr)
	p.WithVolumes = withVolumes
	return p, res
}

// WipeInfo is everything the wizard shows before anything is changed.
type WipeInfo struct {
	Sizes          Sizes
	Elsewhere      map[string][]string // image ID -> containers outside the stack using it
	Preview        Preview             // what down would remove
	PreviewVolumes Preview             // the same with -v; only gathered when the stack has volumes
	PreviewErr     string              // first line of why the dry run failed, if it did
}

// GatherWipeInfo collects sizes, image sharing and the removal dry run. Every
// part is read-only, and a failing part degrades only itself.
func GatherWipeInfo(ctx context.Context, ex runner.Executor, s Stack, images []ServiceImage) WipeInfo {
	info := WipeInfo{
		Sizes:     GatherSizes(ctx, ex, s, images),
		Elsewhere: UsedElsewhere(ctx, ex, s.Name, images),
	}
	p, res := WipePreview(ctx, ex, s, false)
	info.Preview = p
	if !res.OK() {
		info.PreviewErr = firstLine(res.Stderr)
	}
	if len(info.Sizes.VolumeList) > 0 {
		pv, resv := WipePreview(ctx, ex, s, true)
		info.PreviewVolumes = pv
		if !resv.OK() && info.PreviewErr == "" {
			info.PreviewErr = firstLine(resv.Stderr)
		}
	}
	return info
}
