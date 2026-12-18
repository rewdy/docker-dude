package compose

import (
	"context"
	"strings"

	"github.com/rewdy/docker-dude/internal/runner"
)

// RemoveOutcome says what happened to one volume.
type RemoveOutcome int

const (
	Removed RemoveOutcome = iota
	Skipped               // left alone on purpose: in use, or already gone
	Failed                // Docker refused for some other reason
)

func (o RemoveOutcome) String() string { return [...]string{"removed", "skipped", "failed"}[o] }

// RemoveResult is the outcome for one requested volume.
type RemoveResult struct {
	Volume  Volume // as it was when the deletion was requested
	Outcome RemoveOutcome
	Reason  string        // plain English for Skipped and Failed
	Raw     string        // first line of Docker's own message, if any
	Result  runner.Result // the command that ran; zero when none did
}

// RemoveReport is every result of one deletion, in the order requested.
type RemoveReport struct {
	Results []RemoveResult
}

// Count returns how many results have the outcome.
func (r RemoveReport) Count(o RemoveOutcome) int {
	n := 0
	for _, x := range r.Results {
		if x.Outcome == o {
			n++
		}
	}
	return n
}

// Freed is the size of the volumes that were actually removed, not of those that
// were requested. It is unknown if any removed volume's size was unknown.
func (r RemoveReport) Freed() Size {
	total := Size{Known: true}
	for _, x := range r.Results {
		if x.Outcome != Removed {
			continue
		}
		if !x.Volume.Size.Known {
			total.Known = false
			continue
		}
		total.Bytes += x.Volume.Size.Bytes
	}
	return total
}

// RemoveArgs is the argv for removing one volume. The app never uses
// `volume prune`: its target set can change between the preview and the run.
func RemoveArgs(name string) []string { return []string{"volume", "rm", name} }

// RemoveVolumes deletes the requested volumes one at a time.
//
// Immediately before deleting, usage is read again, so a volume that gained a
// container since it was marked is skipped and named, not deleted. A volume
// Docker refuses to remove because it is in use is also a skip, with Docker's
// reason, not a failure of the whole action. Every command is returned so it can
// be logged, and one volume failing never stops the others.
func RemoveVolumes(ctx context.Context, ex runner.Executor, requested []Volume) RemoveReport {
	var rep RemoveReport

	current := map[string]Volume{}
	known := false
	if vols, _, err := ListVolumes(ctx, ex); err == nil {
		known = true
		for _, v := range vols {
			current[v.Name] = v
		}
	}

	for _, want := range requested {
		r := RemoveResult{Volume: want}

		if !known {
			r.Outcome = Skipped
			r.Reason = "Docker's usage could not be re-read, so the volume was left alone."
			rep.Results = append(rep.Results, r)
			continue
		}
		now, exists := current[want.Name]
		switch {
		case !exists:
			r.Outcome, r.Reason = Skipped, "It no longer exists."
			rep.Results = append(rep.Results, r)
			continue
		case now.InUse():
			r.Outcome = Skipped
			r.Reason = "It is in use by a container now, so it was left alone."
			rep.Results = append(rep.Results, r)
			continue
		}

		res := ex.Run(ctx, RemoveArgs(want.Name)...)
		r.Result = res
		switch {
		case res.OK():
			r.Outcome = Removed
		default:
			r.Raw = firstLine(res.Stderr)
			low := strings.ToLower(res.Stderr)
			switch {
			case strings.Contains(low, "volume is in use"):
				r.Outcome = Skipped
				r.Reason = "Docker says it is in use by a container, so it was left alone."
			case strings.Contains(low, "no such volume"):
				r.Outcome, r.Reason = Skipped, "It no longer exists."
			default:
				r.Outcome = Failed
				r.Reason = "Docker could not remove it."
			}
		}
		rep.Results = append(rep.Results, r)
	}
	return rep
}
