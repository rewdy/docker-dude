package compose

import (
	"context"
	"testing"

	"github.com/rewdy/docker-dude/internal/runner"
)

func TestParseSize(t *testing.T) {
	cases := map[string]Size{
		"2MB": {2_000_000, true}, "3.476GB": {3_476_000_000, true}, "1.095kB": {1095, true},
		"0B": {0, true}, "43.51MB": {43_510_000, true}, "1TB": {1_000_000_000_000, true},
		"N/A": {}, "": {}, "abc": {}, "-5MB": {}, "MB": {},
	}
	for in, want := range cases {
		if got := ParseSize(in); got != want {
			t.Errorf("ParseSize(%q)=%+v want %+v", in, got, want)
		}
	}
}

// df_v.json holds the real dd-fx volume plus one synthetic entry for another
// project, so the filter is tested against a volume that must not be counted.
func TestParseVolumeSizesCountsOnlyThisProject(t *testing.T) {
	total, names, err := ParseVolumeSizes(fixture(t, "df_v.json"), "dd-fx")
	if err != nil {
		t.Fatal(err)
	}
	if !total.Known || total.Bytes != 2_000_000 || len(names) != 1 || names[0] != "dd-fx_data" {
		t.Fatalf("total=%+v names=%v", total, names)
	}
	other, onames, _ := ParseVolumeSizes(fixture(t, "df_v.json"), "other-project")
	if other.Bytes != 3_400_000_000 || len(onames) != 1 {
		t.Fatalf("other: %+v %v", other, onames)
	}
}

func TestParseVolumeSizesNoVolumes(t *testing.T) {
	total, names, err := ParseVolumeSizes(fixture(t, "df_v.json"), "no-such-project")
	if err != nil || !total.Known || total.Bytes != 0 || len(names) != 0 {
		t.Fatalf("a stack without volumes has a known size of zero: %+v %v %v", total, names, err)
	}
}

func TestParseVolumeSizesUnreadableSizeMakesTotalUnknown(t *testing.T) {
	in := `{"Volumes":[{"Name":"p_a","Size":"1MB","Labels":"com.docker.compose.project=p"},{"Name":"p_b","Size":"N/A","Labels":"com.docker.compose.project=p"}]}`
	total, names, err := ParseVolumeSizes([]byte(in), "p")
	if err != nil || total.Known || len(names) != 2 {
		t.Fatalf("total=%+v names=%v err=%v", total, names, err)
	}
}

func TestParseVolumeSizesInvalid(t *testing.T) {
	if _, _, err := ParseVolumeSizes([]byte("{"), "p"); err == nil {
		t.Fatal("invalid json must error")
	}
}

func TestParseBuildCacheSizeReal(t *testing.T) {
	if got := ParseBuildCacheSize(fixture(t, "df_totals.ndjson")); !got.Known || got.Bytes != 3_476_000_000 {
		t.Fatalf("got %+v", got)
	}
	if got := ParseBuildCacheSize([]byte("junk\n{}")); got.Known {
		t.Fatalf("no build cache row: unknown, got %+v", got)
	}
}

func TestImageSizesCountsSharedImagesOnce(t *testing.T) {
	imgs := []ServiceImage{
		{Service: "a", ImageID: "sha256:1", Size: 100},
		{Service: "b", ImageID: "sha256:1", Size: 100}, // same image
		{Service: "c", ImageID: "sha256:2", Size: 50},
		{Service: "d"}, // not on disk
	}
	total, n := ImageSizes(imgs)
	if total.Bytes != 150 || n != 2 || !total.Known {
		t.Fatalf("total=%+v n=%d", total, n)
	}
}

func TestGatherSizesAllSources(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{
		"system df -v --format json": {Stdout: string(fixture(t, "df_v.json"))},
		"system df --format json":    {Stdout: string(fixture(t, "df_totals.ndjson"))},
	}}
	imgs := []ServiceImage{{Service: "web", ImageID: "sha256:1", Size: 62_661_000}}
	got := GatherSizes(context.Background(), f, Stack{Name: "dd-fx"}, imgs)

	if got.Images.Bytes != 62_661_000 || got.ImageCount != 1 {
		t.Fatalf("images: %+v", got)
	}
	if got.Volumes.Bytes != 2_000_000 || len(got.VolumeList) != 1 {
		t.Fatalf("volumes: %+v", got)
	}
	if got.BuildCache.Bytes != 3_476_000_000 {
		t.Fatalf("build cache: %+v", got.BuildCache)
	}
}

// A failing source marks only its own size unknown; the others still show.
func TestGatherSizesFailuresAreIndependent(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{
		"system df -v --format json": {ExitCode: 1, Err: errString("x"), Stderr: "boom"},
		"system df --format json":    {Stdout: string(fixture(t, "df_totals.ndjson"))},
	}}
	got := GatherSizes(context.Background(), f, Stack{Name: "dd-fx"}, nil)
	if got.Volumes.Known {
		t.Fatal("volumes must be unknown when df -v fails")
	}
	if !got.BuildCache.Known {
		t.Fatal("build cache must still be shown")
	}
	if !got.Images.Known || got.Images.Bytes != 0 {
		t.Fatalf("images are known locally: %+v", got.Images)
	}
}

func TestSizeHuman(t *testing.T) {
	cases := map[Size]string{
		{}: "unknown", {0, true}: "0B", {999, true}: "999B", {1500, true}: "1.5kB",
		{2_000_000, true}: "2MB", {62_661_000, true}: "62.7MB", {3_476_000_000, true}: "3.5GB",
	}
	for z, want := range cases {
		if got := z.Human(); got != want {
			t.Errorf("%+v: got %q want %q", z, got, want)
		}
	}
}

func TestGatherSizesFallsBackToVolumeNames(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{
		"system df -v --format json": {ExitCode: 1, Err: errString("x")},
		"volume ls --format json":    {Stdout: string(fixture(t, "volume_ls.ndjson"))},
	}}
	got := GatherSizes(context.Background(), f, Stack{Name: "ddv-proj"}, nil)
	if got.Volumes.Known {
		t.Fatal("a failed df -v must leave sizes unknown")
	}
	if !got.VolumeListKnown || len(got.VolumeList) != 2 {
		t.Fatalf("volume names must survive a failed df -v: %+v", got)
	}
	seen := map[string]bool{}
	for _, name := range got.VolumeList {
		seen[name] = true
	}
	if !seen["ddv-proj_data"] || !seen["ddv-proj_empty"] {
		t.Fatalf("unexpected volumes: %v", got.VolumeList)
	}
}

func TestGatherSizesReportsUnknownVolumeList(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{
		"system df -v --format json": {ExitCode: 1, Err: errString("x")},
		"volume ls --format json":    {ExitCode: 1, Err: errString("x")},
	}}
	got := GatherSizes(context.Background(), f, Stack{Name: "ddv-proj"}, nil)
	if got.VolumeListKnown {
		t.Fatal("neither source worked, so the list must be marked unknown")
	}
}
