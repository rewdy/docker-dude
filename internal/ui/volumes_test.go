package ui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/explain"
)

// fakeVolumes serves canned volumes and counts how often they were read.
type fakeVolumes struct {
	mu     sync.Mutex
	vols   []compose.Volume
	source compose.VolumeSource
	err    error
	calls  int
}

func (f *fakeVolumes) Volumes(context.Context) ([]compose.Volume, compose.VolumeSource, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return append([]compose.Volume(nil), f.vols...), f.source, f.err
}

func (f *fakeVolumes) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func volHarness(t *testing.T) (Model, *fakeVolumes) {
	t.Helper()
	m, _ := boot(t, newBackend())
	// Pin the table's clock to the fixture date: sampleVolumes derives ages from
	// volNow, so rendering with time.Now would drift the goldens day by day.
	m.vols.table = pinnedVolTable()
	fv := &fakeVolumes{vols: sampleVolumes()}
	return m.WithVolumes(fv), fv
}

// ---- 2.3 toggle and polling ------------------------------------------------

func TestVKeyOpensTheMachineWideList(t *testing.T) {
	m, fv := volHarness(t)
	m = run(t, m, key("v"))

	if m.mode != modeVolumes {
		t.Fatal("v should open the volumes view")
	}
	v := m.View()
	for _, want := range []string{"VOLUMES - all, by size", "fabric3-workspace", "vscode", "in use", "8 volume(s)"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "VOLUMES - all, by size - ") {
		t.Errorf("volumes are machine-wide, so the stack name is not part of the title:\n%s", v)
	}
	if fv.count() != 1 {
		t.Fatalf("one listing expected, got %d", fv.count())
	}
}

func TestVolumesListIsNotLimitedByTheSelectedStack(t *testing.T) {
	m, _ := volHarness(t)
	m = run(t, m, key("v"))
	before := len(m.vols.table.all)
	m = run(t, m, key("down")) // stacks pane focused: pick another stack
	if m.stacks.selectedName() != "other-stack" {
		t.Fatalf("setup: %q", m.stacks.selectedName())
	}
	if len(m.vols.table.all) != before || len(m.vols.table.rows()) != before {
		t.Fatalf("every volume stays listed: %d -> %d", before, len(m.vols.table.rows()))
	}
}

func TestSelectedStacksVolumesAreMarkedWithAnArrow(t *testing.T) {
	m, fv := volHarness(t)
	fv.vols = append(fv.vols, compose.Volume{Name: "vylor-chat-api_data", Owner: "vylor-chat-api", Size: sz(5), UsageKnown: true})
	m = run(t, m, key("v"))
	var line string
	for _, l := range strings.Split(stripANSI(m.View()), "\n") {
		if strings.Contains(l, "vylor-chat-api_data") {
			line = l
		}
	}
	if !strings.Contains(line, "> vylor-chat-api_data") {
		t.Fatalf("the selected stack's volume should be marked: %q", line)
	}
}

func TestVKeyAgainRestoresThePreviousViewSelectionAndStack(t *testing.T) {
	m, _ := volHarness(t)
	m = run(t, m, key("enter"))
	m = run(t, m, key("down")) // container selection moves
	cont, stack := m.table.sel, m.stacks.selectedName()

	m = run(t, m, key("v"))
	m = run(t, m, key("v"))

	if m.mode != modeContainers || m.table.sel != cont || m.stacks.selectedName() != stack {
		t.Fatalf("mode=%v container=%d->%d stack=%s->%s", m.mode, cont, m.table.sel, stack, m.stacks.selectedName())
	}
	if !strings.Contains(m.View(), "CONTAINERS - vylor-chat-api") {
		t.Fatalf("containers table not restored:\n%s", m.View())
	}
}

func TestVKeyFromTheImagesViewReturnsToImages(t *testing.T) {
	m, _, _ := withImages(t)
	m = m.WithVolumes(&fakeVolumes{vols: sampleVolumes()})
	m = run(t, m, key("i"))
	m = run(t, m, key("v"))
	m = run(t, m, key("v"))
	if m.mode != modeImages {
		t.Fatalf("closing volumes returns to where the user was: mode=%v", m.mode)
	}
}

func TestVolumesAreOnlyReadWhileTheViewIsOpen(t *testing.T) {
	m, fv := volHarness(t)
	for range 3 {
		m = run(t, m, tickMsg{})
	}
	if fv.count() != 0 {
		t.Fatalf("df -v must not run while the view is closed: %d calls", fv.count())
	}

	m = run(t, m, key("v"))
	opened := fv.count()
	m = run(t, m, tickMsg{})
	m = run(t, m, tickMsg{})
	if fv.count() != opened+2 {
		t.Fatalf("an open view refreshes on each tick: %d -> %d", opened, fv.count())
	}

	m = run(t, m, key("v")) // close
	closed := fv.count()
	for range 3 {
		m = run(t, m, tickMsg{})
	}
	if fv.count() != closed {
		t.Fatalf("closing the view stops the polling: %d -> %d", closed, fv.count())
	}
}

func TestOverlappingTicksDoNotStackVolumeListings(t *testing.T) {
	m, fv := volHarness(t)
	m = run(t, m, key("v"))
	before := fv.count()
	m.vols.loading = true // a listing is still in flight
	nm, cmd := m.Update(tickMsg{})
	if cmd != nil {
		run(t, nm.(Model), cmd())
	}
	if fv.count() != before {
		t.Fatalf("a second listing started while one was in flight: %d -> %d", before, fv.count())
	}
}

func TestVolumeRefreshKeepsSelectionAndMarks(t *testing.T) {
	m, fv := volHarness(t)
	m = run(t, m, key("v"))
	m = run(t, m, key("enter"))
	m = run(t, m, key("down"))
	m = run(t, m, key("down"))
	sel := m.vols.table.sel
	m.vols.table.marked["vscode"] = true

	fv.vols[0], fv.vols[3] = fv.vols[3], fv.vols[0]
	m = run(t, m, tickMsg{})

	if m.vols.table.sel != sel || !m.vols.table.marked["vscode"] {
		t.Fatalf("selection %q->%q marked=%v", sel, m.vols.table.sel, m.vols.table.marked)
	}
}

func TestVolumesNeverReachTheCommandLog(t *testing.T) {
	m, _ := volHarness(t)
	m = run(t, m, key("v"))
	m = run(t, m, tickMsg{})
	if len(m.log) != 0 {
		t.Fatalf("listing volumes is not a user action: %+v", m.log)
	}
}

func TestVolumesEmptyMachine(t *testing.T) {
	m, fv := volHarness(t)
	fv.vols = nil
	m = run(t, m, key("v"))
	if !strings.Contains(m.View(), "no volumes on this machine") {
		t.Fatalf("empty state missing:\n%s", m.View())
	}
}

func TestVolumesListingFailureIsExplained(t *testing.T) {
	m, fv := volHarness(t)
	fv.err = errors.New("could not list volumes: Cannot connect to the Docker daemon")
	fv.vols = nil
	m = run(t, m, key("v"))
	v := m.View()
	if !strings.Contains(v, "could not list volumes") || !strings.Contains(v, "Cannot connect") {
		t.Fatalf("got:\n%s", v)
	}
}

func TestDegradedListingSaysWhySizesAreUnknown(t *testing.T) {
	m, fv := volHarness(t)
	for i := range fv.vols {
		fv.vols[i].Size = compose.Size{}
	}
	fv.source = compose.SourceDegraded
	m = run(t, m, key("v"))
	v := flatten(m.View())
	if !strings.Contains(v, "Sizes unavailable: docker system df -v failed") {
		t.Fatalf("the user must be told why every size reads unknown:\n%s", v)
	}
	if !strings.Contains(v, "fabric3-workspace") {
		t.Fatal("names are still listed")
	}
}

func TestVolumesUnavailableWithoutASource(t *testing.T) {
	m, _ := boot(t, newBackend())
	m = run(t, m, key("v"))
	if m.mode != modeContainers || !strings.Contains(m.notice.text, "unavailable") {
		t.Fatalf("mode=%v notice=%q", m.mode, m.notice.text)
	}
}

func TestVolumeNavigationFollowsFocus(t *testing.T) {
	m, _ := volHarness(t)
	m = run(t, m, key("v"))
	first := m.vols.table.sel

	m = run(t, m, key("down")) // stacks pane focused: changes the stack, not the volume
	if m.vols.table.sel != first {
		t.Fatal("down on the stacks pane must not move the volume selection")
	}
	m = run(t, m, key("enter"))
	m = run(t, m, key("down"))
	if m.vols.table.sel == first {
		t.Fatal("down in the list moves the volume selection")
	}
	m = run(t, m, key("esc"))
	if m.focus != paneStacks || m.mode != modeVolumes {
		t.Fatalf("esc steps back without leaving the view: focus=%v mode=%v", m.focus, m.mode)
	}
}

func TestVolumesHintsFollowFocus(t *testing.T) {
	m, _ := volHarness(t)
	m = run(t, m, key("v"))
	stacks := strings.Join(hintKeys(m), " ")
	if !strings.Contains(" "+stacks+" ", " enter ") || !strings.Contains(" "+stacks+" ", " v ") {
		t.Fatalf("stacks-pane hints: %s", stacks)
	}
	m = run(t, m, key("enter"))
	list := strings.Join(hintKeys(m), " ")
	if !strings.Contains(" "+list+" ", " esc ") || strings.Contains(" "+list+" ", " r ") {
		t.Fatalf("list hints: %s", list)
	}
}

func TestContainerActionKeysDoNothingInTheVolumesView(t *testing.T) {
	m, _, _ := withActions(t)
	fv := &fakeVolumes{vols: sampleVolumes()}
	m = m.WithVolumes(fv)
	fa := m.act.(*fakeActions)
	m = run(t, m, key("v"))
	for _, k := range []string{"r", "p", "s", "d", "D", "f", "F", "W"} {
		m = run(t, m, key(k))
	}
	if len(fa.called()) != 0 {
		t.Fatalf("no container action may run from the volumes view: %v", fa.called())
	}
}

func TestVolumesViewFitsEverySize(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {120, 40}, {60, 20}, {40, 16}} {
		m, _ := volHarness(t)
		m = run(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		m = run(t, m, key("v"))
		lines := strings.Split(m.View(), "\n")
		if len(lines) > sz[1] {
			t.Errorf("%dx%d: %d lines overflow", sz[0], sz[1], len(lines))
		}
	}
}

func TestFilterAndSortKeysChangeTheListAndTitle(t *testing.T) {
	m, _ := volHarness(t)
	m = run(t, m, key("v"))
	if !strings.Contains(m.View(), "VOLUMES - all, by size") {
		t.Fatalf("setup:\n%s", m.View())
	}
	m = run(t, m, key("f"))
	m = run(t, m, key("o"))
	v := m.View()
	if !strings.Contains(v, "VOLUMES - unused, by age") {
		t.Fatalf("the title must name the active filter and sort:\n%s", v)
	}
	if strings.Contains(v, "web_cache") {
		t.Fatalf("the unused filter listed a volume that is in use:\n%s", v)
	}
	if m.vols.table.filter != filterUnused || m.vols.table.sort != sortAge {
		t.Fatalf("filter=%v sort=%v", m.vols.table.filter, m.vols.table.sort)
	}
}

func TestFilterKeyWorksFromEitherPane(t *testing.T) {
	m, _ := volHarness(t)
	m = run(t, m, key("v"))
	for _, enter := range []bool{false, true} {
		if enter {
			m = run(t, m, key("enter"))
		}
		before := m.vols.table.filter
		m = run(t, m, key("f"))
		if m.vols.table.filter == before {
			t.Fatalf("f did nothing with focus=%v", m.focus)
		}
	}
}

// Every key that means something in the container or images view must be inert
// here, from both panes: restart/pause/down on the selected stack is a real hazard.
func TestEveryContainerActionKeyIsInertInTheVolumesViewFromBothPanes(t *testing.T) {
	for _, step := range []bool{false, true} {
		m, _, _ := withActions(t)
		m = m.WithVolumes(&fakeVolumes{vols: sampleVolumes()})
		fa := m.act.(*fakeActions)
		m = run(t, m, key("v"))
		if step {
			m = run(t, m, key("enter"))
		}
		// `p` peeks and `d` deletes in this view; both have their own tests. `D` (down
		// with volumes) must stay inert: a stray capital here must not take a stack down.
		for _, k := range []string{"r", "s", "D", "F", "W", "c"} {
			m = run(t, m, key(k))
			if !strings.Contains(m.notice.text, "does not act on volumes") {
				t.Errorf("focus step=%v key %s: expected guidance, got %q", step, k, m.notice.text)
			}
			m.notice = notice{}
		}
		if len(fa.called()) != 0 || m.modal != nil || m.busy != 0 {
			t.Fatalf("step=%v: nothing may run, open or start: calls=%v modal=%v busy=%d", step, fa.called(), m.modal != nil, m.busy)
		}
	}
}

func cardTitles(m Model) []string {
	var out []string
	for _, c := range m.modal.(*explainer).cards {
		out = append(out, c.Title)
	}
	return out
}

func selectVolume(t *testing.T, m Model, name string) Model {
	t.Helper()
	if m.focus != paneContainers {
		m = run(t, m, key("enter"))
	}
	index := func(n string) int {
		for i, r := range m.vols.table.rows() {
			if r.Vol.Name == n {
				return i
			}
		}
		return -1
	}
	want := index(name)
	if want < 0 {
		t.Fatalf("volume %q is not listed", name)
	}
	for range len(m.vols.table.rows()) + 1 {
		cur := index(m.vols.table.sel)
		switch {
		case cur == want:
			return m
		case cur < want:
			m = run(t, m, key("down"))
		default:
			m = run(t, m, key("up"))
		}
	}
	t.Fatalf("volume %q not reachable; at %q", name, m.vols.table.sel)
	return m
}

func TestExplainerLeadsWithTheFocusedVolumesStatus(t *testing.T) {
	cases := []struct {
		volume, first, second string
	}{
		{"web_cache", "In use", "Volumes"},
		{"litellm_postgres-data", "Unused, stack is down", "Volumes"},
		{"vscode", "Unused", "No owner"},
		{anonName('a'), "Unused", "Anonymous volume"},
	}
	for _, c := range cases {
		m, _ := volHarness(t)
		m = run(t, m, key("v"))
		m = selectVolume(t, m, c.volume)
		m = run(t, m, key("?"))
		titles := cardTitles(m)
		if titles[0] != c.first || titles[1] != c.second {
			t.Errorf("%s: cards %v, want %q then %q", c.volume, titles, c.first, c.second)
		}
	}
}

func TestUnlabelledExplainerPointsAtPeekAndSaysWhy(t *testing.T) {
	m, _ := volHarness(t)
	m = run(t, m, key("v"))
	m = selectVolume(t, m, "vscode")
	m = run(t, m, key("?"))
	m = run(t, m, key("right"))
	v := flatten(m.View())
	for _, want := range []string{"No owner", "cannot say who made it", "Press p to peek"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
}

func TestVolumeExplainerFromTheStacksPaneStartsWithTheView(t *testing.T) {
	m, _ := volHarness(t)
	m = run(t, m, key("v"))
	m = run(t, m, key("?"))
	if titles := cardTitles(m); titles[0] != "Volumes" {
		t.Fatalf("no volume focused: lead with the view itself, got %v", titles)
	}
}

func TestEveryVolumeStatusHasAnExplainerCard(t *testing.T) {
	for _, s := range compose.AllVolumeStatuses() {
		if _, ok := explain.For(s.Key()); !ok {
			t.Errorf("status %q (%s) has no explainer", s, s.Key())
		}
	}
}

// The delete key must be advertised whenever the list is focused, even on the
// narrowest bar we render, because it is what marking is for.
func TestDeleteIsAdvertisedAtEveryWidthWhenTheListIsFocused(t *testing.T) {
	for _, w := range []int{120, 100, 80, 60, 50} {
		m, _ := volHarness(t)
		m = run(t, m, tea.WindowSizeMsg{Width: w, Height: 24})
		m = run(t, m, key("v"))
		m = run(t, m, key("enter"))
		bar := stripANSI(hintBar(m.hints(), w))
		if !strings.Contains(bar, "d delete") {
			t.Errorf("width %d: d delete is not on the hint bar: %q", w, bar)
		}
		if !strings.Contains(bar, "q quit") || !strings.Contains(bar, "? explain") {
			t.Errorf("width %d: help and quit stay pinned: %q", w, bar)
		}
	}
}
