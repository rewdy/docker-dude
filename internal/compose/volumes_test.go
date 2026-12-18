package compose

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/rewdy/docker-dude/internal/runner"
)

func volByName(vs []Volume) map[string]Volume {
	m := map[string]Volume{}
	for _, v := range vs {
		m[v.Name] = v
	}
	return m
}

// ---- 1.2 parsing -----------------------------------------------------------

func TestParseVolumesDFRealFixture(t *testing.T) {
	vs, err := ParseVolumesDF(fixture(t, "df_volumes.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 6 {
		t.Fatalf("got %d volumes", len(vs))
	}
	by := volByName(vs)

	data := by["ddv-proj_data"]
	if data.Owner != "ddv-proj" || !data.Size.Known || data.Size.Bytes != 2_300_000 || !data.UsageKnown || data.Links != 0 {
		t.Fatalf("data volume: %+v", data)
	}
	if data.Empty() {
		t.Fatal("a volume holding data is not empty")
	}
	empty := by["ddv-proj_empty"]
	if !empty.Empty() || empty.Owner != "ddv-proj" {
		t.Fatalf("empty volume: %+v", empty)
	}
	if un := by["ddv-unlabelled"]; un.Owner != "" || un.Size.Bytes != 700_000 {
		t.Fatalf("unlabelled volume must have no owner: %+v", un)
	}
	if live := by["ddv-live_db"]; !live.InUse() || live.Links != 1 {
		t.Fatalf("in-use volume: %+v", live)
	}
	// A stopped container still references the volume: docker refuses to delete it.
	if st := by["ddv-stopped"]; !st.InUse() {
		t.Fatalf("a volume held by a stopped container is in use: %+v", st)
	}
}

func TestAnonymousVolumeIsRecognisedAndShortened(t *testing.T) {
	vs, _ := ParseVolumesDF(fixture(t, "df_volumes.json"))
	var anon Volume
	for _, v := range vs {
		if v.Anonymous() {
			anon = v
		}
	}
	if anon.Name == "" || len(anon.Name) != 64 {
		t.Fatalf("anonymous volume not found: %+v", anon)
	}
	if got := anon.ShortName(); got != anon.Name[:12]+"…" {
		t.Fatalf("short name: %q", got)
	}
	named := Volume{Name: "fabric3-workspace"}
	if named.Anonymous() || named.ShortName() != "fabric3-workspace" {
		t.Fatal("a named volume is shown whole")
	}
	// 64 characters but not hexadecimal, or hexadecimal but the wrong length.
	for _, n := range []string{strings.Repeat("g", 64), strings.Repeat("a", 63), strings.Repeat("a", 65), strings.ToUpper(strings.Repeat("a", 64))} {
		if (Volume{Name: n}).Anonymous() {
			t.Errorf("%q is not an anonymous volume name", n)
		}
	}
}

func TestParseVolumesDFUnreadableFields(t *testing.T) {
	in := `{"Volumes":[
		{"Name":"a","Size":"N/A","Links":"N/A","Labels":""},
		{"Name":"b","Size":"","Links":"-1","Labels":""},
		{"Name":"c","Size":"1MB","Links":"2","Labels":"com.docker.compose.project=p"}]}`
	vs, err := ParseVolumesDF([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	by := volByName(vs)
	if by["a"].Size.Known || by["a"].UsageKnown || by["a"].InUse() {
		t.Fatalf("N/A must stay unknown, not zero: %+v", by["a"])
	}
	if by["b"].UsageKnown {
		t.Fatal("a negative link count is not a count")
	}
	if !by["c"].InUse() || by["c"].Owner != "p" {
		t.Fatalf("c: %+v", by["c"])
	}
	if _, err := ParseVolumesDF([]byte("{")); err == nil {
		t.Fatal("invalid json must error")
	}
}

func TestParseVolumeLSHasNoSizeOrUsage(t *testing.T) {
	vs, err := ParseVolumeLS(fixture(t, "volume_ls.ndjson"))
	if err != nil || len(vs) != 6 {
		t.Fatalf("vs=%d err=%v", len(vs), err)
	}
	for _, v := range vs {
		if v.Size.Known || v.UsageKnown {
			t.Fatalf("volume ls prints N/A for both; they must stay unknown: %+v", v)
		}
	}
	if volByName(vs)["ddv-proj_data"].Owner != "ddv-proj" {
		t.Fatal("labels still give the owner")
	}
}

func TestParseCreatedFromInspect(t *testing.T) {
	m, err := ParseCreated(fixture(t, "volume_inspect.json"))
	if err != nil || len(m) != 6 {
		t.Fatalf("m=%d err=%v", len(m), err)
	}
	if c := m["ddv-proj_data"]; c.Year() < 2026 || c.IsZero() {
		t.Fatalf("created: %v", c)
	}
	partial := `[{"Name":"x","CreatedAt":"not a date"},{"Name":"y","CreatedAt":"2026-01-02T03:04:05Z"}]`
	m, err = ParseCreated([]byte(partial))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m["x"]; ok {
		t.Fatal("an unreadable date leaves age unknown, not the zero time")
	}
	if m["y"].IsZero() {
		t.Fatal("a good date is kept")
	}
	if m, err := ParseCreated(nil); err != nil || len(m) != 0 {
		t.Fatalf("empty input: %v %v", m, err)
	}
}

func TestParseNames(t *testing.T) {
	got := ParseNames(fixture(t, "volume_ls_dangling.txt"))
	if !got["ddv-proj_data"] || got["ddv-stopped"] || got["ddv-live_db"] {
		t.Fatalf("unused set must exclude volumes held by any container: %v", got)
	}
	if len(ParseNames([]byte("\n  \n"))) != 0 {
		t.Fatal("blank lines are not names")
	}
}

// ---- 1.3 classification ----------------------------------------------------

func TestClassifyEveryCombination(t *testing.T) {
	running := []Stack{{Name: "up", Running: 2}}
	cases := []struct {
		name string
		v    Volume
		want VolumeStatus
	}{
		{"in use", Volume{Owner: "up", Links: 1, UsageKnown: true}, VolInUse},
		{"in use, owner down", Volume{Owner: "gone", Links: 2, UsageKnown: true}, VolInUse},
		{"unused, owner running", Volume{Owner: "up", UsageKnown: true}, VolUnused},
		{"unused, owner has no containers", Volume{Owner: "gone", UsageKnown: true}, VolUnusedStackDown},
		{"unused, owner listed but nothing running", Volume{Owner: "idle", UsageKnown: true}, VolUnusedStackDown},
		{"unused, no owner", Volume{UsageKnown: true}, VolUnused},
		{"usage unknown", Volume{Owner: "up"}, VolUsageUnknown},
		{"usage unknown, no owner", Volume{}, VolUsageUnknown},
	}
	stacks := append(running, Stack{Name: "idle", Running: 0})
	for _, c := range cases {
		if got := Classify(c.v, stacks); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestStackDown(t *testing.T) {
	stacks := []Stack{{Name: "a", Running: 1}, {Name: "b", Running: 0}}
	for project, want := range map[string]bool{"a": false, "b": true, "absent": true, "": false} {
		if got := StackDown(project, stacks); got != want {
			t.Errorf("StackDown(%q)=%v want %v", project, got, want)
		}
	}
}

func TestEveryVolumeStatusHasWordingAndKey(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range AllVolumeStatuses() {
		if s.String() == "" || s.Key() == "" || seen[s.String()] || seen[s.Key()] {
			t.Errorf("status %d: bad or duplicate wording/key %q %q", s, s.String(), s.Key())
		}
		seen[s.String()], seen[s.Key()] = true, true
	}
	if len(AllVolumeStatuses()) != 4 {
		t.Fatalf("expected 4 statuses, got %d", len(AllVolumeStatuses()))
	}
}

func TestVolumeEmptyIsNotUnknown(t *testing.T) {
	if (Volume{}).Empty() {
		t.Fatal("an unknown size is not empty: it is treated as data")
	}
	if !(Volume{Size: Size{Known: true}}).Empty() {
		t.Fatal("0B known is empty")
	}
}

// ---- 1.4 list reader -------------------------------------------------------

func volFake(t *testing.T) *runner.Fake {
	return &runner.Fake{Results: map[string]runner.Result{
		"system df -v --format json": {Stdout: string(fixture(t, "df_volumes.json"))},
	}}
}

func volInspectKey(vs []Volume) string {
	names := make([]string, len(vs))
	for i, v := range vs {
		names[i] = v.Name
	}
	sort.Strings(names)
	return "volume inspect " + strings.Join(names, " ")
}

func TestListVolumesFull(t *testing.T) {
	f := volFake(t)
	dfv, _ := ParseVolumesDF(fixture(t, "df_volumes.json"))
	f.Results[volInspectKey(dfv)] = runner.Result{Stdout: string(fixture(t, "volume_inspect.json"))}

	vs, src, err := ListVolumes(context.Background(), f)
	if err != nil || src != SourceFull || len(vs) != 6 {
		t.Fatalf("vs=%d src=%v err=%v", len(vs), src, err)
	}
	by := volByName(vs)
	if by["ddv-proj_data"].Created.IsZero() || !by["ddv-proj_data"].Size.Known {
		t.Fatalf("size and age expected: %+v", by["ddv-proj_data"])
	}
	// One inspect for every volume, not one per volume.
	inspects := 0
	for _, c := range f.Calls {
		if len(c) > 1 && c[0] == "volume" && c[1] == "inspect" {
			inspects++
		}
	}
	if inspects != 1 {
		t.Fatalf("expected a single inspect call, got %d", inspects)
	}
}

func TestListVolumesFallsBackWhenDFFails(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{
		"system df -v --format json":    {ExitCode: 1, Err: errString("x"), Stderr: "timeout"},
		"volume ls --format json":       {Stdout: string(fixture(t, "volume_ls.ndjson"))},
		"volume ls -q -f dangling=true": {Stdout: string(fixture(t, "volume_ls_dangling.txt"))},
	}}
	vs, src, err := ListVolumes(context.Background(), f)
	if err != nil || src != SourceDegraded || len(vs) != 6 {
		t.Fatalf("vs=%d src=%v err=%v", len(vs), src, err)
	}
	by := volByName(vs)
	for _, v := range vs {
		if v.Size.Known {
			t.Fatalf("no size is available without df: %+v", v)
		}
	}
	if by["ddv-proj_data"].InUse() || !by["ddv-stopped"].InUse() || !by["ddv-live_db"].InUse() {
		t.Fatalf("usage must come from the dangling filter, counting stopped containers: %+v", by)
	}
	if by["ddv-proj_data"].Owner != "ddv-proj" {
		t.Fatal("owners still come from labels")
	}
}

func TestListVolumesFallbackWithoutUsageLeavesItUnknown(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{
		"system df -v --format json":    {ExitCode: 1, Err: errString("x")},
		"volume ls --format json":       {Stdout: string(fixture(t, "volume_ls.ndjson"))},
		"volume ls -q -f dangling=true": {ExitCode: 1, Err: errString("x")},
	}}
	vs, _, err := ListVolumes(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if v.UsageKnown || v.InUse() {
			t.Fatalf("unknown usage must not be reported as unused or in use: %+v", v)
		}
	}
}

func TestListVolumesTotalFailureIsAnError(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{
		"system df -v --format json": {ExitCode: 1, Err: errString("x")},
		"volume ls --format json":    {ExitCode: 1, Err: errString("x"), Stderr: "Cannot connect to the Docker daemon\nmore"},
	}}
	_, _, err := ListVolumes(context.Background(), f)
	if err == nil || !strings.Contains(err.Error(), "Cannot connect") || strings.Contains(err.Error(), "more") {
		t.Fatalf("err=%v", err)
	}
}

func TestListVolumesAgeFailureNeverFailsTheList(t *testing.T) {
	f := volFake(t) // no inspect result: the fake reports failure
	vs, src, err := ListVolumes(context.Background(), f)
	if err != nil || src != SourceFull || len(vs) != 6 {
		t.Fatalf("a missing age must not fail the list: %v %v %d", err, src, len(vs))
	}
	for _, v := range vs {
		if !v.Created.IsZero() {
			t.Fatalf("age must be unknown: %+v", v)
		}
	}
}

func TestListVolumesEmptyMachine(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{
		"system df -v --format json": {Stdout: `{"Volumes":[]}`},
	}}
	vs, _, err := ListVolumes(context.Background(), f)
	if err != nil || len(vs) != 0 {
		t.Fatalf("vs=%d err=%v", len(vs), err)
	}
	for _, c := range f.Calls {
		if len(c) > 1 && c[1] == "inspect" {
			t.Fatal("no volumes: nothing to inspect")
		}
	}
}

func TestTotalSizes(t *testing.T) {
	vs := []Volume{
		{Name: "a", Size: Size{100, true}, UsageKnown: true},
		{Name: "b", Size: Size{50, true}, UsageKnown: true, Links: 1},
		{Name: "c", Size: Size{25, true}, UsageKnown: true},
	}
	all, unused := TotalSizes(vs)
	if all.Bytes != 175 || unused.Bytes != 125 || !all.Known || !unused.Known {
		t.Fatalf("all=%+v unused=%+v", all, unused)
	}
	vs = append(vs, Volume{Name: "d", UsageKnown: true}) // unused, size unknown
	all, unused = TotalSizes(vs)
	if all.Known || unused.Known {
		t.Fatalf("an unknown size must make the total unknown, not undercount: %+v %+v", all, unused)
	}
	vs[3] = Volume{Name: "d", Links: 1, UsageKnown: true} // in use, size unknown
	all, unused = TotalSizes(vs)
	if all.Known || !unused.Known || unused.Bytes != 125 {
		t.Fatalf("an unknown in-use volume cannot make the unused total unknown: %+v %+v", all, unused)
	}
	if all, unused := TotalSizes(nil); !all.Known || all.Bytes != 0 || !unused.Known {
		t.Fatalf("no volumes: a known zero: %+v %+v", all, unused)
	}
}

func TestSummariseIsALowerBoundWhenSizesAreUnknown(t *testing.T) {
	vs := []Volume{
		{Name: "a", Size: Size{100, true}, UsageKnown: true},
		{Name: "b", Size: Size{50, true}, UsageKnown: true, Links: 1},
		{Name: "c", UsageKnown: true},           // unused, size unknown
		{Name: "d", UsageKnown: true, Links: 1}, // in use, size unknown
	}
	all, unused := Summarise(vs)
	if all.Known != 150 || all.Unknown != 2 || !all.AtLeast {
		t.Fatalf("all: %+v", all)
	}
	if unused.Known != 100 || unused.Unknown != 1 {
		t.Fatalf("an unknown in-use volume must not count against the unused total: %+v", unused)
	}
	if got := all.Human(); got != "150B+ (2 unknown)" {
		t.Fatalf("human: %q", got)
	}
	exact, _ := Summarise(vs[:2])
	if exact.AtLeast || exact.Human() != "150B" {
		t.Fatalf("with every size known the figure is exact: %+v %q", exact, exact.Human())
	}
	if none, _ := Summarise(nil); none.Human() != "0B" {
		t.Fatalf("no volumes: %q", none.Human())
	}
}
