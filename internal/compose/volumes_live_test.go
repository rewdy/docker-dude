package compose

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rewdy/docker-dude/internal/runner"
)

// TestVolumesLive runs listing, peek and removal against the real Docker CLI.
// It acts only on volumes named in DD_E2E_VOLUMES (comma separated, all of which
// must start with "ddv-"), so it can never touch a real volume.
//
//	DD_E2E_VOLUMES=ddv-live-data,ddv-live-used,ddv-live-empty go test ./internal/compose -run VolumesLive -v
//
// ddv-live-data holds files, ddv-live-used is mounted by a container, and
// ddv-live-empty is empty.
func TestVolumesLive(t *testing.T) {
	raw := os.Getenv("DD_E2E_VOLUMES")
	if raw == "" {
		t.Skip("set DD_E2E_VOLUMES to throwaway volumes (ddv-*) to run")
	}
	names := strings.Split(raw, ",")
	for _, n := range names {
		if !strings.HasPrefix(n, "ddv-") {
			t.Fatalf("SAFETY STOP: %q is not a throwaway (ddv-*) volume", n)
		}
	}
	ex := runner.Docker{}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	vols, src, err := ListVolumes(ctx, ex)
	if err != nil || src != SourceFull {
		t.Fatalf("list: src=%v err=%v", src, err)
	}
	by := volByName(vols)
	data, used, empty := by["ddv-live-data"], by["ddv-live-used"], by["ddv-live-empty"]
	if !data.Size.Known || data.Size.Bytes < 1_000_000 || data.InUse() || data.Created.IsZero() {
		t.Fatalf("data volume: %+v", data)
	}
	if !used.InUse() || used.Links < 1 {
		t.Fatalf("a mounted volume must read as in use: %+v", used)
	}
	if !empty.Empty() || empty.InUse() {
		t.Fatalf("empty volume: %+v", empty)
	}
	t.Logf("listed %d volumes on the machine; throwaways read correctly", len(vols))

	p, res, err := PeekVolume(ctx, ex, "ddv-live-data", nil)
	if err != nil || p.Empty || len(p.Entries) == 0 || !res.OK() {
		t.Fatalf("peek: %+v err=%v", p, err)
	}
	t.Logf("peek: %s -> %d entries, largest %s %dB", p.Command[:60]+"...", len(p.Entries), p.Entries[0].Name, p.Entries[0].Bytes)
	if p, _, err = PeekVolume(ctx, ex, "ddv-live-used", nil); err != nil || p.Total == 0 {
		t.Fatalf("a volume in use can still be peeked read-only: %+v err=%v", p, err)
	}
	if p, _, err = PeekVolume(ctx, ex, "ddv-live-empty", nil); err != nil || !p.Empty {
		t.Fatalf("empty peek: %+v err=%v", p, err)
	}
	if _, _, err = PeekVolume(ctx, ex, "ddv-live-nope", nil); err == nil {
		t.Fatal("a missing volume must be reported")
	}
	left := ex.Run(ctx, "ps", "-a", "--filter", "name=docker-dude-peek-", "--format", "{{.Names}}")
	if strings.TrimSpace(left.Stdout) != "" {
		t.Fatalf("a helper container was left behind: %q", left.Stdout)
	}

	rep := RemoveVolumes(ctx, ex, []Volume{data, used, empty})
	got := map[string]RemoveOutcome{}
	for _, r := range rep.Results {
		got[r.Volume.Name] = r.Outcome
		t.Logf("%-16s %-8s %s", r.Volume.Name, r.Outcome, r.Reason)
	}
	if got["ddv-live-data"] != Removed || got["ddv-live-empty"] != Removed || got["ddv-live-used"] != Skipped {
		t.Fatalf("outcomes: %v", got)
	}
	if rep.Freed().Bytes != data.Size.Bytes+empty.Size.Bytes {
		t.Fatalf("freed counts only what was removed: %+v", rep.Freed())
	}
	after, _, _ := ListVolumes(ctx, ex)
	am := volByName(after)
	if _, ok := am["ddv-live-data"]; ok {
		t.Fatal("the data volume should be gone")
	}
	if _, ok := am["ddv-live-used"]; !ok {
		t.Fatal("the volume in use must have survived")
	}
}
