package compose

import (
	"bufio"
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/rewdy/docker-dude/internal/runner"
)

// Size is a byte count that may be unknown. Unknown is not zero: the wizard
// shows "unknown" and keeps the option usable rather than claiming nothing.
type Size struct {
	Bytes int64
	Known bool
}

// Sizes is what each wipe option would cover.
type Sizes struct {
	Images          Size
	ImageCount      int
	Volumes         Size
	VolumeList      []string // the stack's named volumes
	VolumeListKnown bool     // false when neither source could list volumes
	BuildCache      Size     // machine-wide, shared by every project
}

// ParseSize reads docker's decimal sizes: "2MB", "3.476GB", "1.095kB", "0B".
// Anything else ("N/A", "") is unknown.
func ParseSize(s string) Size {
	s = strings.TrimSpace(s)
	units := []struct {
		suffix string
		mult   float64
	}{{"TB", 1e12}, {"GB", 1e9}, {"MB", 1e6}, {"kB", 1e3}, {"KB", 1e3}, {"B", 1}}
	for _, u := range units {
		if num, ok := strings.CutSuffix(s, u.suffix); ok {
			f, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
			if err != nil || f < 0 {
				return Size{}
			}
			return Size{Bytes: int64(f*u.mult + 0.5), Known: true}
		}
	}
	return Size{}
}

// ParseVolumeSizes reads `docker system df -v --format json` and returns the
// total size and names of volumes labelled as belonging to the compose project.
// Volumes of other projects are never counted.
func ParseVolumeSizes(data []byte, project string) (total Size, names []string, err error) {
	var df struct {
		Volumes []struct {
			Name   string `json:"Name"`
			Size   string `json:"Size"`
			Labels string `json:"Labels"`
		} `json:"Volumes"`
	}
	if err := json.Unmarshal(data, &df); err != nil {
		return Size{}, nil, err
	}
	total.Known = true
	for _, v := range df.Volumes {
		if label(v.Labels, "com.docker.compose.project") != project {
			continue
		}
		names = append(names, v.Name)
		sz := ParseSize(v.Size)
		if !sz.Known {
			total.Known = false // one unreadable volume makes the total unknowable
			continue
		}
		total.Bytes += sz.Bytes
	}
	if len(names) == 0 {
		return Size{Known: true}, nil, nil
	}
	return total, names, nil
}

// ParseBuildCacheSize reads `docker system df --format json` (one object per line)
// and returns the build cache total.
func ParseBuildCacheSize(data []byte) Size {
	sc := bufio.NewScanner(strings.NewReader(string(data)))
	for sc.Scan() {
		var row struct {
			Type string `json:"Type"`
			Size string `json:"Size"`
		}
		if json.Unmarshal([]byte(sc.Text()), &row) == nil && row.Type == "Build Cache" {
			return ParseSize(row.Size)
		}
	}
	return Size{}
}

// ImageSizes totals the stack's images once each, by image ID. Services sharing
// an image are not double counted. Images not on disk contribute nothing.
func ImageSizes(images []ServiceImage) (total Size, count int) {
	seen := map[string]bool{}
	total.Known = true
	for _, img := range images {
		if !img.Local() || seen[img.ImageID] {
			continue
		}
		seen[img.ImageID] = true
		total.Bytes += img.Size
		count++
	}
	return total, count
}

// GatherSizes collects every size the wizard shows. Each source can fail on its
// own; a failure marks only that size unknown.
func GatherSizes(ctx context.Context, ex runner.Executor, s Stack, images []ServiceImage) Sizes {
	var out Sizes
	out.Images, out.ImageCount = ImageSizes(images)

	if res := ex.Run(ctx, "system", "df", "-v", "--format", "json"); res.OK() {
		if total, names, err := ParseVolumeSizes([]byte(res.Stdout), s.Name); err == nil {
			out.Volumes, out.VolumeList, out.VolumeListKnown = total, names, true
		}
	}
	if !out.VolumeListKnown {
		// df -v is the only size source, but volume ls can still say which
		// volumes the stack owns when sizes are unavailable.
		if res := ex.Run(ctx, "volume", "ls", "--format", "json"); res.OK() {
			if vols, err := ParseVolumeLS([]byte(res.Stdout)); err == nil {
				out.VolumeListKnown = true
				for _, v := range vols {
					if v.Owner == s.Name {
						out.VolumeList = append(out.VolumeList, v.Name)
					}
				}
			}
		}
	}
	if res := ex.Run(ctx, "system", "df", "--format", "json"); res.OK() {
		out.BuildCache = ParseBuildCacheSize([]byte(res.Stdout))
	}
	return out
}

// Human renders a size as "62.7MB", or "unknown".
func (z Size) Human() string {
	if !z.Known {
		return "unknown"
	}
	const k = 1000.0
	f := float64(z.Bytes)
	trim := func(v float64) string { return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 1, 64), ".0") }
	switch {
	case z.Bytes < 1000:
		return strconv.FormatInt(z.Bytes, 10) + "B"
	case f < k*k:
		return trim(f/k) + "kB"
	case f < k*k*k:
		return trim(f/(k*k)) + "MB"
	default:
		return trim(f/(k*k*k)) + "GB"
	}
}
