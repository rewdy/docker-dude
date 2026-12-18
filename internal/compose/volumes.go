package compose

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rewdy/docker-dude/internal/runner"
)

// Volume is one Docker volume as the volumes view shows it.
type Volume struct {
	Name   string
	Driver string
	Owner  string // compose project label; "" when the volume has none
	Size   Size   // unknown is not zero
	Links  int    // containers referencing it, running or stopped; meaningful only if UsageKnown

	UsageKnown bool
	Created    time.Time // zero when unknown
}

// Anonymous reports whether the volume was created without a name: Docker gives
// those a 64-character hexadecimal one.
func (v Volume) Anonymous() bool { return anonRE.MatchString(v.Name) }

var anonRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ShortName shortens an anonymous volume's name for display and leaves every
// other name whole, so a named volume can always be recognised.
func (v Volume) ShortName() string {
	if v.Anonymous() {
		return v.Name[:12] + "…"
	}
	return v.Name
}

// Empty reports whether Docker says the volume holds nothing. An unknown size
// is not empty: it is treated as data wherever that matters.
func (v Volume) Empty() bool { return v.Size.Known && v.Size.Bytes == 0 }

// InUse reports whether any container, running or stopped, references the
// volume. Docker refuses to delete such a volume, so the app never offers it.
func (v Volume) InUse() bool { return v.UsageKnown && v.Links > 0 }

// VolumeStatus is the single usage verdict shown for a volume.
type VolumeStatus int

const (
	VolUnused          VolumeStatus = iota // nothing references it
	VolInUse                               // a container references it
	VolUnusedStackDown                     // unused, and its owning stack is not running
	VolUsageUnknown                        // Docker did not say
	numVolStatuses
)

func (s VolumeStatus) String() string {
	return [...]string{"unused", "in use", "unused, stack is down", "unknown"}[s]
}

// Key is the explainer key for the status.
func (s VolumeStatus) Key() string {
	return [...]string{"volume:unused", "volume:in-use", "volume:stack-down", "volume:unknown"}[s]
}

// AllVolumeStatuses lists every status, for coverage tests.
func AllVolumeStatuses() []VolumeStatus {
	out := make([]VolumeStatus, 0, numVolStatuses)
	for s := VolumeStatus(0); s < numVolStatuses; s++ {
		out = append(out, s)
	}
	return out
}

// StackDown reports whether a project has no running containers: it is absent
// from the stack list, or listed with none running. A volume owned by such a
// stack may be that stack's database, so deleting it deserves a warning.
func StackDown(project string, stacks []Stack) bool {
	if project == "" {
		return false
	}
	for _, s := range stacks {
		if s.Name == project {
			return s.Running == 0
		}
	}
	return true
}

// Classify derives a volume's status from its usage and its owner's state.
func Classify(v Volume, stacks []Stack) VolumeStatus {
	switch {
	case !v.UsageKnown:
		return VolUsageUnknown
	case v.Links > 0:
		return VolInUse
	case StackDown(v.Owner, stacks):
		return VolUnusedStackDown
	}
	return VolUnused
}

// ---- parsing ---------------------------------------------------------------

type dfVolume struct {
	Name   string `json:"Name"`
	Driver string `json:"Driver"`
	Size   string `json:"Size"`
	Links  string `json:"Links"`
	Labels string `json:"Labels"`
}

// ParseVolumesDF reads the Volumes of `docker system df -v --format json`, the
// only source of per-volume size and link count.
func ParseVolumesDF(data []byte) ([]Volume, error) {
	var df struct {
		Volumes []dfVolume `json:"Volumes"`
	}
	if err := json.Unmarshal(data, &df); err != nil {
		return nil, fmt.Errorf("parse system df: %w", err)
	}
	out := make([]Volume, 0, len(df.Volumes))
	for _, d := range df.Volumes {
		v := Volume{
			Name:   d.Name,
			Driver: d.Driver,
			Owner:  label(d.Labels, "com.docker.compose.project"),
			Size:   ParseSize(d.Size),
		}
		if n, err := strconv.Atoi(strings.TrimSpace(d.Links)); err == nil && n >= 0 {
			v.Links, v.UsageKnown = n, true
		}
		out = append(out, v)
	}
	return out, nil
}

// ParseVolumeLS reads `docker volume ls --format json` (one object per line).
// It carries names, labels and drivers but no sizes and no usage: Docker prints
// "N/A" for both, so they are left unknown.
func ParseVolumeLS(data []byte) ([]Volume, error) {
	var out []Volume
	sc := bufio.NewScanner(strings.NewReader(string(data)))
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var d dfVolume
		if err := json.Unmarshal([]byte(line), &d); err != nil {
			return nil, fmt.Errorf("parse volume ls: %w", err)
		}
		out = append(out, Volume{Name: d.Name, Driver: d.Driver, Owner: label(d.Labels, "com.docker.compose.project")})
	}
	return out, sc.Err()
}

// ParseNames reads one volume name per line.
func ParseNames(data []byte) map[string]bool {
	set := map[string]bool{}
	for line := range strings.SplitSeq(string(data), "\n") {
		if n := strings.TrimSpace(line); n != "" {
			set[n] = true
		}
	}
	return set
}

// ParseCreated reads `docker volume inspect` output into creation times by name.
func ParseCreated(data []byte) (map[string]time.Time, error) {
	var list []struct {
		Name      string `json:"Name"`
		CreatedAt string `json:"CreatedAt"`
	}
	if strings.TrimSpace(string(data)) == "" {
		return map[string]time.Time{}, nil
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("parse volume inspect: %w", err)
	}
	out := make(map[string]time.Time, len(list))
	for _, e := range list {
		if t, err := time.Parse(time.RFC3339, e.CreatedAt); err == nil {
			out[e.Name] = t
		}
	}
	return out, nil
}

// ---- reading ---------------------------------------------------------------

// VolumeSource says where a listing came from, so the view can say when it is
// working with less than the full picture.
type VolumeSource int

const (
	SourceFull     VolumeSource = iota // sizes and usage from `system df -v`
	SourceDegraded                     // names and usage only; sizes unknown
)

// ListVolumes reads every volume on the machine. Sizes and link counts come from
// one `docker system df -v`; creation times from one `docker volume inspect`
// over all names. If df fails, it falls back to `docker volume ls` for names and
// the `dangling` filter for usage (which, like `volume rm`, treats a stopped
// container as a user), with every size unknown. Age failing never fails the list.
func ListVolumes(ctx context.Context, ex runner.Executor) ([]Volume, VolumeSource, error) {
	var vols []Volume
	source := SourceFull

	if res := ex.Run(ctx, "system", "df", "-v", "--format", "json"); res.OK() {
		v, err := ParseVolumesDF([]byte(res.Stdout))
		if err == nil {
			vols = v
		}
	}
	if vols == nil {
		source = SourceDegraded
		res := ex.Run(ctx, "volume", "ls", "--format", "json")
		if !res.OK() {
			return nil, source, fmt.Errorf("could not list volumes: %s", firstLine(res.Stderr))
		}
		v, err := ParseVolumeLS([]byte(res.Stdout))
		if err != nil {
			return nil, source, err
		}
		vols = v
		if dres := ex.Run(ctx, "volume", "ls", "-q", "-f", "dangling=true"); dres.OK() {
			unused := ParseNames([]byte(dres.Stdout))
			for i := range vols {
				vols[i].UsageKnown = true
				if !unused[vols[i].Name] {
					vols[i].Links = 1 // referenced; the exact count is not available
				}
			}
		}
	}

	if len(vols) > 0 {
		names := make([]string, len(vols))
		for i, v := range vols {
			names[i] = v.Name
		}
		sort.Strings(names)
		if res := ex.Run(ctx, append([]string{"volume", "inspect"}, names...)...); res.OK() || res.Stdout != "" {
			if created, err := ParseCreated([]byte(res.Stdout)); err == nil {
				for i := range vols {
					vols[i].Created = created[vols[i].Name]
				}
			}
		}
	}
	return vols, source, nil
}

// TotalSizes returns the combined size of the volumes and of those that are
// unused. If any listed size is unknown the totals say so rather than undercount.
func TotalSizes(vols []Volume) (all, unused Size) {
	all, unused = Size{Known: true}, Size{Known: true}
	for _, v := range vols {
		if !v.Size.Known {
			all.Known = false
			if !v.InUse() {
				unused.Known = false
			}
			continue
		}
		all.Bytes += v.Size.Bytes
		if !v.InUse() && v.UsageKnown {
			unused.Bytes += v.Size.Bytes
		}
	}
	return all, unused
}

// SizeSummary is a total that stays honest and useful when some sizes are
// unknown: the sum of the known ones, how many were unknown, and whether the
// figure is therefore only a lower bound. "unknown" for the whole total would
// throw away every size that is known.
type SizeSummary struct {
	Known   int64 // sum of the sizes that are known
	Unknown int   // volumes whose size is unknown
	AtLeast bool  // true when Unknown > 0: the real total is at least Known
}

// Human renders it: "3.6GB", or "3.6GB+ (1 unknown)".
func (s SizeSummary) Human() string {
	h := Size{Bytes: s.Known, Known: true}.Human()
	if s.Unknown == 0 {
		return h
	}
	return fmt.Sprintf("%s+ (%d unknown)", h, s.Unknown)
}

// Summarise totals the volumes and, separately, the ones not in use.
func Summarise(vols []Volume) (all, unused SizeSummary) {
	for _, v := range vols {
		add := func(s *SizeSummary) {
			if v.Size.Known {
				s.Known += v.Size.Bytes
			} else {
				s.Unknown++
				s.AtLeast = true
			}
		}
		add(&all)
		if !v.InUse() {
			add(&unused)
		}
	}
	return all, unused
}
