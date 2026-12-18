package ui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/theme"
)

var volNow = time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)

func anonName(c byte) string { return strings.Repeat(string(c), 64) }

func sz(b int64) compose.Size { return compose.Size{Bytes: b, Known: true} }

// sampleVolumes covers every kind of volume the view must handle.
func sampleVolumes() []compose.Volume {
	age := func(days int) time.Time { return volNow.Add(-time.Duration(days) * 24 * time.Hour) }
	return []compose.Volume{
		{Name: "fabric3-workspace", Size: sz(1_883_000_000), UsageKnown: true, Created: age(70)},
		{Name: "vscode", Size: sz(737_000_000), UsageKnown: true, Created: age(78)},
		{Name: "litellm_postgres-data", Owner: "litellm", Size: sz(69_000_000), UsageKnown: true, Created: age(5)},
		{Name: "web_cache", Owner: "web", Size: sz(48_000_000), UsageKnown: true, Links: 1, Created: age(2)},
		{Name: "web_empty", Owner: "web", Size: sz(0), UsageKnown: true, Created: age(2)},
		{Name: anonName('a'), Size: sz(66_000_000), UsageKnown: true, Created: age(30)},
		{Name: anonName('b'), Size: sz(0), UsageKnown: true},
		{Name: "mystery", UsageKnown: true}, // size unknown, age unknown
	}
}

func sampleStacksForVolumes() []compose.Stack {
	return []compose.Stack{{Name: "web", Running: 2}, {Name: "litellm", Running: 0}}
}

func pinnedVolTable() *volumeTable {
	t := newVolumeTable()
	t.now = func() time.Time { return volNow }
	return t
}

func newVolTable() *volumeTable {
	t := pinnedVolTable()
	t.setVolumes(sampleVolumes(), sampleStacksForVolumes())
	return t
}

func names(rows []volRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Vol.Name
	}
	return out
}

// ---- 2.2 filters, sort, selection, totals ----------------------------------

func TestVolumesDefaultIsAllLargestFirstUnknownLast(t *testing.T) {
	tb := newVolTable()
	got := names(tb.rows())
	if len(got) != 8 || got[0] != "fabric3-workspace" || got[1] != "vscode" {
		t.Fatalf("largest first: %v", got)
	}
	if got[len(got)-1] != "mystery" {
		t.Fatalf("an unknown size sorts last, not first: %v", got)
	}
	if tb.filter != filterAll || tb.sort != sortSize {
		t.Fatalf("defaults: filter=%v sort=%v", tb.filter, tb.sort)
	}
}

func TestVolumeFilters(t *testing.T) {
	tb := newVolTable()

	tb.cycleFilter() // unused
	for _, r := range tb.rows() {
		if r.Vol.InUse() {
			t.Fatalf("the unused filter listed %s, which is in use", r.Vol.Name)
		}
	}
	if len(tb.rows()) != 7 {
		t.Fatalf("unused: %v", names(tb.rows()))
	}

	tb.cycleFilter() // anonymous
	if got := names(tb.rows()); len(got) != 2 || !strings.HasPrefix(got[0], "aaaa") {
		t.Fatalf("anonymous: %v", got)
	}

	tb.cycleFilter() // first owning stack, alphabetically: litellm
	if tb.filter != filterStack || tb.stackFilter != "litellm" || len(tb.rows()) != 1 {
		t.Fatalf("stack filter: %v %q %v", tb.filter, tb.stackFilter, names(tb.rows()))
	}
	tb.cycleFilter() // web
	if tb.stackFilter != "web" || len(tb.rows()) != 2 {
		t.Fatalf("second stack: %q %v", tb.stackFilter, names(tb.rows()))
	}
	tb.cycleFilter() // wraps to all
	if tb.filter != filterAll || len(tb.rows()) != 8 {
		t.Fatalf("wrap: %v %d", tb.filter, len(tb.rows()))
	}
}

func TestFilterCyclingWithNoOwnersSkipsTheStackFilters(t *testing.T) {
	tb := newVolumeTable()
	tb.setVolumes([]compose.Volume{{Name: "a", UsageKnown: true}}, nil)
	tb.cycleFilter()
	tb.cycleFilter()
	tb.cycleFilter() // anonymous -> nothing to filter by -> all
	if tb.filter != filterAll {
		t.Fatalf("filter=%v", tb.filter)
	}
}

func TestVolumeSorts(t *testing.T) {
	tb := newVolTable()

	tb.cycleSort() // age: oldest first, unknown last
	got := names(tb.rows())
	if got[0] != "vscode" || got[1] != "fabric3-workspace" {
		t.Fatalf("oldest first: %v", got)
	}
	last2 := got[len(got)-2:]
	if !(last2[0] == anonName('b') || last2[0] == "mystery") || !(last2[1] == anonName('b') || last2[1] == "mystery") {
		t.Fatalf("unknown ages sort last: %v", got)
	}

	tb.cycleSort() // name
	got = names(tb.rows())
	for i := 1; i < len(got); i++ {
		if got[i] < got[i-1] {
			t.Fatalf("not sorted by name: %v", got)
		}
	}
	tb.cycleSort() // back to size
	if tb.sort != sortSize {
		t.Fatal("sort should wrap")
	}
}

func TestTitleNamesFilterAndSort(t *testing.T) {
	tb := newVolTable()
	if got := tb.title(); got != "VOLUMES - all, by size" {
		t.Fatalf("title: %q", got)
	}
	tb.cycleFilter()
	tb.cycleSort()
	if got := tb.title(); got != "VOLUMES - unused, by age" {
		t.Fatalf("title: %q", got)
	}
}

func TestTotalsFollowTheFilter(t *testing.T) {
	tb := newVolTable()
	if !strings.Contains(tb.summary(), "8 volume(s)") || strings.Contains(tb.summary(), "unused, ") && false {
		t.Fatalf("summary: %q", tb.summary())
	}
	tb.cycleFilter()
	tb.cycleFilter() // anonymous: 66MB + 0B
	s := tb.summary()
	if !strings.Contains(s, "2 volume(s), 66MB, all unused") {
		t.Fatalf("totals must reflect only the rows listed: %q", s)
	}
}

// One unreadable size must not hide the sizes that are known: the total is shown
// as a lower bound with the number of unknowns, never as a bare "unknown" and
// never as a smaller number presented as exact.
func TestTotalsWithAnUnknownSizeAreALowerBoundNotAnExactFigure(t *testing.T) {
	tb := newVolTable() // "mystery" has an unknown size
	s := tb.summary()
	if !strings.Contains(s, "8 volume(s), 2.8GB+ (1 unknown), 1 in use") {
		t.Fatalf("got %q", s)
	}
	if strings.HasSuffix(strings.Split(s, ",")[1], "unknown") && !strings.Contains(s, "+") {
		t.Fatalf("a bare 'unknown' discards the known sizes: %q", s)
	}
}

func TestAnAnonymousLabelSurvivesNarrowColumns(t *testing.T) {
	plain(t)
	tb := newVolTable()
	out := tb.view(40, 12, theme.Unicode, true)
	if !strings.Contains(out, "(anon)") {
		t.Fatalf("the label must lead so truncation cuts the hex:\n%s", out)
	}
}

func TestSelectionStaysOnTheSameVolumeAcrossSortAndRefresh(t *testing.T) {
	tb := newVolTable()
	tb.move(2) // litellm_postgres-data
	want := tb.sel
	if want != "litellm_postgres-data" {
		t.Fatalf("setup: %q", want)
	}
	tb.cycleSort()
	if r, _ := tb.selected(); r.Vol.Name != want {
		t.Fatalf("selection jumped on re-sort: %q", r.Vol.Name)
	}
	// A refresh that reorders the list must not move the selection either.
	vols := sampleVolumes()
	vols[0], vols[2] = vols[2], vols[0]
	tb.setVolumes(vols, sampleStacksForVolumes())
	if r, _ := tb.selected(); r.Vol.Name != want {
		t.Fatalf("selection jumped on refresh: %q", r.Vol.Name)
	}
}

func TestSelectionMovesToTheNearestRowWhenItsVolumeLeavesTheList(t *testing.T) {
	tb := newVolTable()
	tb.move(3)
	gone := tb.sel
	var kept []compose.Volume
	for _, v := range sampleVolumes() {
		if v.Name != gone {
			kept = append(kept, v)
		}
	}
	tb.setVolumes(kept, sampleStacksForVolumes())
	r, ok := tb.selected()
	if !ok || r.Vol.Name == gone {
		t.Fatalf("selection must land on a listed volume: %+v %v", r.Vol.Name, ok)
	}
	tb.setVolumes(nil, nil)
	if _, ok := tb.selected(); ok {
		t.Fatal("nothing to select")
	}
	tb.move(1) // must not panic
}

func TestMarksSurviveFilterChangesAndDropWhenAVolumeDisappears(t *testing.T) {
	tb := newVolTable()
	tb.marked["vscode"], tb.marked["gone-volume"] = true, true
	tb.setVolumes(sampleVolumes(), sampleStacksForVolumes())
	if !tb.marked["vscode"] || tb.marked["gone-volume"] {
		t.Fatalf("marks: %v", tb.marked)
	}
	tb.cycleFilter()
	tb.cycleFilter() // anonymous hides vscode
	if !tb.marked["vscode"] {
		t.Fatal("a filter must not lose a mark")
	}
}

func TestOwnersAreSortedAndDistinct(t *testing.T) {
	got := newVolTable().owners()
	if strings.Join(got, ",") != "litellm,web" {
		t.Fatalf("owners: %v", got)
	}
}

// ---- 2.1 table rendering ---------------------------------------------------

func TestVolumesTableGolden(t *testing.T) {
	plain(t)
	tb := newVolTable()
	tb.selStack = "web"
	for _, w := range []int{120, 80, 50} {
		out := tb.view(w, 14, theme.Unicode, true)
		for i, l := range strings.Split(out, "\n") {
			if n := lipgloss.Width(l); n > w {
				t.Fatalf("width %d line %d is %d wide: %q", w, i, n, l)
			}
		}
		golden(t, "volumes_"+strconv.Itoa(w), out+"\n")
	}
}

func TestVolumesTableContent(t *testing.T) {
	plain(t)
	tb := newVolTable()
	tb.selStack = "web"
	tb.marked["vscode"] = true
	out := tb.view(120, 14, theme.Unicode, true)
	for _, want := range []string{
		"VOLUME", "STATUS", "SIZE", "OWNER", "AGE",
		"fabric3-workspace", "1.9GB", "70d",
		"(anon) aaaaaaaaaaaa…", // anonymous names shortened and labelled
		"in use", "unused, stack is down", "unused",
		"unknown", // the size of "mystery"
		"8 volume(s)", "1 marked",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, anonName('a')) {
		t.Errorf("the full 64-character name must not be shown:\n%s", out)
	}
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.Contains(l, "vscode"):
			if !strings.HasPrefix(l, "x ") {
				t.Errorf("a marked volume shows x in the margin: %q", l)
			}
		case strings.Contains(l, "web_cache"), strings.Contains(l, "web_empty"):
			if !strings.HasPrefix(l, "> ") {
				t.Errorf("the selected stack's volumes are marked with >: %q", l)
			}
		case strings.Contains(l, "fabric3-workspace"):
			if !strings.HasPrefix(l, "  ") {
				t.Errorf("an ordinary volume has a blank margin: %q", l)
			}
		}
	}
}

// STATUS is what the user acts on, so it survives down to narrow widths.
func TestVolumesTableKeepsVolumeAndStatusWhenNarrow(t *testing.T) {
	plain(t)
	tb := newVolTable()
	for _, w := range []int{120, 80, 60, 50, 40} {
		hdr := strings.Split(tb.view(w, 12, theme.Unicode, true), "\n")[1]
		for _, must := range []string{"VOLUME", "STATUS"} {
			if !strings.Contains(hdr, must) {
				t.Errorf("width %d lost %s: %q", w, must, hdr)
			}
		}
		out := tb.view(w, 12, theme.Unicode, true)
		if strings.Contains(out, "unused, stack is d…") || strings.Contains(out, "unused, sta…") {
			t.Errorf("width %d truncated a status:\n%s", w, out)
		}
	}
	wide := strings.Split(tb.view(120, 12, theme.Unicode, true), "\n")[1]
	if !strings.Contains(wide, "OWNER") || !strings.Contains(wide, "AGE") {
		t.Errorf("wide layout shows every column: %q", wide)
	}
	narrow := strings.Split(tb.view(50, 12, theme.Unicode, true), "\n")[1]
	if strings.Contains(narrow, "AGE") {
		t.Errorf("AGE is dropped first: %q", narrow)
	}
}

func TestVolumesTableEmptyStates(t *testing.T) {
	plain(t)
	if out := newVolumeTable().view(60, 4, theme.Unicode, true); !strings.Contains(out, "no volumes on this machine") {
		t.Fatalf("got:\n%s", out)
	}
	tb := newVolTable()
	tb.filter = filterAnonymous
	tb.setVolumes([]compose.Volume{{Name: "a", UsageKnown: true}}, nil)
	if out := tb.view(80, 5, theme.Unicode, true); !strings.Contains(out, "no volumes match the anonymous filter") {
		t.Fatalf("a filter that excludes everything says so, not 'no volumes':\n%s", out)
	}
}

func TestVolumesTableScrollsToKeepTheSelectionVisible(t *testing.T) {
	plain(t)
	var vols []compose.Volume
	for i := range 30 {
		vols = append(vols, compose.Volume{Name: "vol-" + strconv.Itoa(100+i), Size: sz(int64(1000 - i)), UsageKnown: true})
	}
	tb := newVolumeTable()
	tb.now = func() time.Time { return volNow }
	tb.setVolumes(vols, nil)
	tb.move(25)
	out := tb.view(80, 8, theme.Unicode, true)
	if !strings.Contains(out, tb.sel) {
		t.Fatalf("the selected row scrolled out of view:\n%s", out)
	}
	if n := len(strings.Split(out, "\n")); n != 8 {
		t.Fatalf("height %d", n)
	}
}

func TestInUseAndStackDownColours(t *testing.T) {
	cases := map[compose.VolumeStatus]string{
		compose.VolInUse: theme.Green, compose.VolUnused: theme.Mint,
		compose.VolUnusedStackDown: theme.Amber, compose.VolUsageUnknown: theme.Dim,
	}
	for st, want := range cases {
		if got := (volRow{Status: st}).statusColor(); got != want {
			t.Errorf("%v: got %s want %s", st, got, want)
		}
	}
}

func TestUnknownSizeIsShownInCautionStyleNotAsZero(t *testing.T) {
	if sizeText(compose.Volume{}) != "unknown" || sizeText(compose.Volume{Size: sz(0)}) != "0B" {
		t.Fatal("unknown and zero must read differently")
	}
}

// However narrow the pane, a row must never be wider than the pane: that is what
// pushes the screen past the terminal edge.
func TestVolumesTableNeverWiderThanItsPane(t *testing.T) {
	plain(t)
	tb := newVolTable()
	tb.selStack = "web"
	for w := 60; w >= 6; w-- {
		for i, l := range strings.Split(tb.view(w, 14, theme.Unicode, true), "\n") {
			if n := lipgloss.Width(l); n > w {
				t.Fatalf("pane width %d: line %d is %d wide: %q", w, i, n, l)
			}
		}
	}
}

func TestVolumesTableKeepsTheNameReadableBeforeCuttingTheStatus(t *testing.T) {
	plain(t)
	tb := newVolTable()
	out := tb.view(27, 12, theme.Unicode, true) // the right pane of a 50-column terminal
	if !strings.Contains(out, "STATUS") || !strings.Contains(out, "VOLUME") {
		t.Fatalf("both key columns survive:\n%s", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "vscode") && !strings.Contains(l, "unused") {
			t.Fatalf("a short name keeps its status visible: %q", l)
		}
	}
}

func TestSummaryStatesTheUnusedTotalOnlyWhenItDiffers(t *testing.T) {
	tb := newVolumeTable()
	tb.setVolumes([]compose.Volume{
		{Name: "a", Size: sz(100), UsageKnown: true},
		{Name: "b", Size: sz(50), UsageKnown: true, Links: 1},
	}, nil)
	if got := tb.summary(); got != "2 volume(s), 150B, 100B unused" {
		t.Fatalf("differing totals are both shown: %q", got)
	}
	tb.setVolumes([]compose.Volume{{Name: "a", Size: sz(100), UsageKnown: true}}, nil)
	if got := tb.summary(); got != "1 volume(s), 100B, all unused" {
		t.Fatalf("identical totals are said once: %q", got)
	}
}

func TestMarkedCountComesFirstSoANarrowPaneCannotCutIt(t *testing.T) {
	plain(t)
	tb := newVolTable()
	tb.marked["vscode"] = true
	if !strings.HasPrefix(tb.summary(), "1 marked | ") {
		t.Fatalf("summary: %q", tb.summary())
	}
	out := tb.view(40, 10, theme.Unicode, true)
	if !strings.Contains(strings.Split(out, "\n")[0], "1 marked") {
		t.Fatalf("the count must survive a 40-column pane:\n%s", out)
	}
}

// The wording is a claim about the volumes. A 0B volume in use leaves the two byte
// totals identical, which once made the summary say "all unused" with a volume in
// use. Found by reading the real machine through the app.
func TestSummaryNeverSaysAllUnusedWhileAVolumeIsInUse(t *testing.T) {
	tb := newVolumeTable()
	tb.setVolumes([]compose.Volume{
		{Name: "a", Size: sz(100), UsageKnown: true},
		{Name: "b", Size: sz(0), UsageKnown: true, Links: 1}, // in use, empty: totals stay equal
	}, nil)
	got := tb.summary()
	if strings.Contains(got, "all unused") || !strings.Contains(got, "1 in use") {
		t.Fatalf("got %q", got)
	}
	if got != "2 volume(s), 100B, 1 in use" {
		t.Fatalf("got %q", got)
	}
	// With a volume in use that holds data, the totals differ and are both stated.
	tb.setVolumes([]compose.Volume{
		{Name: "a", Size: sz(100), UsageKnown: true},
		{Name: "b", Size: sz(40), UsageKnown: true, Links: 1},
	}, nil)
	if got := tb.summary(); got != "2 volume(s), 140B, 100B unused" {
		t.Fatalf("got %q", got)
	}
	// With nothing in use, it is true to say so.
	tb.setVolumes([]compose.Volume{{Name: "a", Size: sz(100), UsageKnown: true}}, nil)
	if got := tb.summary(); got != "1 volume(s), 100B, all unused" {
		t.Fatalf("got %q", got)
	}
}
