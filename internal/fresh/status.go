// Package fresh decides how up to date each service's image is.
package fresh

import (
	"fmt"
	"time"

	"github.com/rewdy/docker-dude/internal/compose"
)

// Status is the single freshness verdict shown for a service.
type Status int

// Statuses, in the priority order Derive applies them.
const (
	Unknown        Status = iota // registry not consulted or no answer; age is the only signal
	Current                      // matches the registry
	Newer                        // the registry has a different image for this tag
	BuiltLocally                 // built from a Dockerfile; no upstream to compare
	RecreateNeeded               // a newer image is on disk but the container still runs the old one
	NotOnDisk                    // the image has never been pulled or built here
	numStatuses
)

func (s Status) String() string {
	return [...]string{"unknown", "current", "newer available", "built locally", "pulled, not recreated", "not on disk"}[s]
}

// All lists every status, for coverage tests.
func All() []Status {
	out := make([]Status, 0, numStatuses)
	for s := Status(0); s < numStatuses; s++ {
		out = append(out, s)
	}
	return out
}

// Facts are the inputs to the verdict.
type Facts struct {
	Image    compose.ServiceImage
	Upstream compose.UpstreamResult // zero value means "not checked yet"
	Checked  bool                   // an upstream answer (even unknown) has arrived
}

// Derive applies the documented priority:
//
//	not on disk  >  pulled-not-recreated  >  newer available  >  built locally  >  current  >  unknown
//
// An image missing from disk comes first because nothing else is meaningful.
// A container on an old image comes next because it is a certain, local fact
// that restarting does not fix, and it is the one a user can act on at once.
func Derive(f Facts) Status {
	switch {
	case !f.Image.Local():
		return NotOnDisk
	case f.Image.RecreateNeeded():
		return RecreateNeeded
	case f.Checked && f.Upstream.State == compose.UpstreamNewer:
		return Newer
	case f.Image.Built:
		return BuiltLocally
	case f.Checked && f.Upstream.State == compose.UpstreamCurrent:
		return Current
	}
	return Unknown
}

// CautionAge is how old an image must be before its age is flagged when no
// upstream answer is available to say whether that matters.
const CautionAge = 60 * 24 * time.Hour

// Age returns how long ago the image was created. A zero creation time gives 0.
func Age(created, now time.Time) time.Duration {
	if created.IsZero() || now.Before(created) {
		return 0
	}
	return now.Sub(created)
}

// FormatAge renders an age compactly: "3h", "70d", "5mo", "2y". Zero reads "-".
func FormatAge(d time.Duration) string {
	const day = 24 * time.Hour
	switch {
	case d <= 0:
		return "-"
	case d < time.Hour:
		return fmt.Sprintf("%dm", max(int(d.Minutes()), 1))
	case d < day:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 90*day:
		return fmt.Sprintf("%dd", int(d/day))
	case d < 2*365*day:
		return fmt.Sprintf("%dmo", int(d/(30*day)))
	default:
		return fmt.Sprintf("%dy", int(d/(365*day)))
	}
}

// AgeCaution reports whether the age should be shown in the caution style: only
// when the registry gave no answer and the image is old. A confirmed-current
// image is never flagged, however old, because a pinned tag can be fine.
func AgeCaution(f Facts, now time.Time) bool {
	if Derive(f) != Unknown {
		return false
	}
	return Age(f.Image.Created, now) > CautionAge
}

// Key is the explainer key for the status.
func (s Status) Key() string {
	return [...]string{"status:unknown", "status:current", "status:newer", "status:built", "status:recreate", "status:not-on-disk"}[s]
}
