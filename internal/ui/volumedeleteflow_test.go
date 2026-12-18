package ui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/runner"
)

// fakeRemover records exactly which volumes it was asked to remove, and can be
// told how each one ends.
type fakeRemover struct {
	mu       sync.Mutex
	asked    [][]string
	outcomes map[string]compose.RemoveOutcome
	reasons  map[string]string
	block    chan struct{}
}

func (f *fakeRemover) Remove(_ context.Context, vols []compose.Volume) compose.RemoveReport {
	names := make([]string, len(vols))
	for i, v := range vols {
		names[i] = v.Name
	}
	f.mu.Lock()
	f.asked = append(f.asked, names)
	f.mu.Unlock()
	if f.block != nil {
		<-f.block
	}
	var rep compose.RemoveReport
	for _, v := range vols {
		r := compose.RemoveResult{Volume: v, Outcome: compose.Removed,
			Result: runner.Result{Args: []string{"docker", "volume", "rm", v.Name}}}
		if o, ok := f.outcomes[v.Name]; ok {
			r.Outcome = o
			r.Reason = f.reasons[v.Name]
			if o != compose.Removed {
				r.Result.ExitCode, r.Result.Err, r.Result.Stderr = 1, errors.New("x"), "Error response from daemon: "+f.reasons[v.Name]
				r.Raw = "Error response from daemon: " + f.reasons[v.Name]
			}
		}
		rep.Results = append(rep.Results, r)
	}
	return rep
}

func (f *fakeRemover) all() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, a := range f.asked {
		out = append(out, a...)
	}
	return out
}

func delHarness(t *testing.T) (Model, *fakeRemover, *fakeVolumes) {
	t.Helper()
	m, fv := volHarness(t)
	fr := &fakeRemover{outcomes: map[string]compose.RemoveOutcome{}, reasons: map[string]string{}}
	return m.WithRemover(fr), fr, fv
}

func inList(t *testing.T, m Model) Model {
	t.Helper()
	m = run(t, m, key("v"))
	return run(t, m, key("enter"))
}

func typed(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		m = run(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return m
}

// ---- 4.1 marking through the keys ---------------------------------------------

func TestSpaceMarksTheSelectedVolumeAndShowsItInTheTotals(t *testing.T) {
	m, _, _ := delHarness(t)
	m = inList(t, m)
	m = selectVolume(t, m, "vscode")
	m = run(t, m, key(" "))
	if !m.vols.table.marked["vscode"] {
		t.Fatal("space should mark")
	}
	if v := m.View(); !strings.Contains(v, "1 marked") || !strings.Contains(v, "x vscode") {
		t.Fatalf("the mark and count must be visible:\n%s", v)
	}
	m = run(t, m, key(" "))
	if m.vols.table.marked["vscode"] {
		t.Fatal("space again unmarks")
	}
}

func TestMarkingAVolumeInUseIsRefusedAndExplained(t *testing.T) {
	m, _, _ := delHarness(t)
	m = inList(t, m)
	m = selectVolume(t, m, "web_cache")
	m = run(t, m, key(" "))
	if m.vols.table.marked["web_cache"] || !strings.Contains(m.notice.text, "web_cache is in use") {
		t.Fatalf("marked=%v notice=%q", m.vols.table.marked, m.notice.text)
	}
}

func TestMarkAllAndClearKeys(t *testing.T) {
	m, _, _ := delHarness(t)
	m = inList(t, m)
	m = run(t, m, key("a"))
	if len(m.vols.table.marked) != 7 || m.vols.table.marked["web_cache"] {
		t.Fatalf("a marks every unused volume and none in use: %d", len(m.vols.table.marked))
	}
	m = run(t, m, key("x"))
	if len(m.vols.table.marked) != 0 {
		t.Fatal("x clears")
	}
	m.vols.table.filter = filterStack
	m.vols.table.stackFilter = "nobody"
	m = run(t, m, key("a"))
	if !strings.Contains(m.notice.text, "no unused volumes") {
		t.Fatalf("nothing to mark must say so: %q", m.notice.text)
	}
}

func TestMarkKeysNeedTheListFocusedSoTheUserSeesWhatIsSelected(t *testing.T) {
	m, fr, _ := delHarness(t)
	m = run(t, m, key("v")) // stacks pane still focused
	for _, k := range []string{" ", "a", "d"} {
		m = run(t, m, key(k))
		if !strings.Contains(m.notice.text, "Press enter to step into the list") {
			t.Errorf("%q from the stacks pane: %q", k, m.notice.text)
		}
		m.notice = notice{}
	}
	if len(m.vols.table.marked) != 0 || m.modal != nil || len(fr.all()) != 0 {
		t.Fatal("nothing may be marked, opened or deleted from the stacks pane")
	}
}

// ---- 4.2 the confirmation through the keys -----------------------------------------

func TestDeleteSelectedVolumeShowsConfirmationAndDeletesNothingYet(t *testing.T) {
	m, fr, _ := delHarness(t)
	m = inList(t, m)
	m = selectVolume(t, m, "vscode")
	m = run(t, m, key("d"))

	if _, ok := m.modal.(*volumeConfirm); !ok {
		t.Fatalf("modal=%T notice=%q", m.modal, m.notice.text)
	}
	if len(fr.all()) != 0 {
		t.Fatal("opening the confirmation must delete nothing")
	}
	v := flatten(m.View())
	for _, want := range []string{"Delete 1 volume?", "vscode 737MB", "frees 737MB", `Type its name "vscode"`} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	golden(t, "volume_confirm_name", m.View()+"\n")
}

func TestDeleteMarkedVolumesListsThemAllWithTheTotal(t *testing.T) {
	m, fr, _ := delHarness(t)
	m = inList(t, m)
	m = selectVolume(t, m, "vscode")
	m = run(t, m, key(" "))
	m = selectVolume(t, m, "litellm_postgres-data")
	m = run(t, m, key(" "))
	m = run(t, m, key("d"))

	v := flatten(m.View())
	for _, want := range []string{
		"Delete 2 volumes?", "frees 806MB", "vscode 737MB", "litellm_postgres-data 69MB (litellm)",
		"Type the number of volumes (2)", "Belongs to a stack that is down: litellm",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	if len(fr.all()) != 0 {
		t.Fatal("nothing deleted before confirming")
	}
	golden(t, "volume_confirm_count", m.View()+"\n")
}

func TestMarkedVolumesWinOverTheSelectedOne(t *testing.T) {
	m, fr, _ := delHarness(t)
	m = inList(t, m)
	m = selectVolume(t, m, "litellm_postgres-data")
	m = run(t, m, key(" "))
	m = selectVolume(t, m, "fabric3-workspace") // selected, but not marked
	m = run(t, m, key("d"))
	m = typed(t, m, "1")
	m = run(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: nil})
	if c, ok := m.modal.(*volumeConfirm); ok {
		if len(c.rows) != 1 || c.rows[0].Vol.Name != "litellm_postgres-data" {
			t.Fatalf("the selected-but-unmarked volume must not be in the target: %+v", names(c.rows))
		}
	} else {
		t.Fatalf("modal=%T", m.modal)
	}
	if len(fr.all()) != 0 {
		t.Fatal("not yet")
	}
}

func TestDeleteOnAVolumeInUseOpensNothingAndExplains(t *testing.T) {
	m, fr, _ := delHarness(t)
	m = inList(t, m)
	m = selectVolume(t, m, "web_cache")
	m = run(t, m, key("d"))
	if m.modal != nil || !strings.Contains(m.notice.text, "in use") || len(fr.all()) != 0 {
		t.Fatalf("modal=%v notice=%q", m.modal != nil, m.notice.text)
	}
}

func TestDeleteWithMarksHiddenByAFilterRefusesRatherThanActOnWhatIsUnseen(t *testing.T) {
	m, fr, _ := delHarness(t)
	m = inList(t, m)
	m = selectVolume(t, m, "vscode")
	m = run(t, m, key(" "))
	m = run(t, m, key("f"))
	m = run(t, m, key("f")) // anonymous: hides vscode
	m = run(t, m, key("d"))
	if m.modal != nil || !strings.Contains(m.notice.text, "hidden by the anonymous filter") || len(fr.all()) != 0 {
		t.Fatalf("modal=%v notice=%q", m.modal != nil, m.notice.text)
	}
}

// ---- 4.3 the tiers, end to end ----------------------------------------------------

func TestEmptyVolumeNeedsOneKeypressEndToEnd(t *testing.T) {
	m, fr, _ := delHarness(t)
	m = inList(t, m)
	m = selectVolume(t, m, "web_empty")
	m = run(t, m, key("d"))
	for _, k := range []string{"x", "enter", "q"} {
		m = run(t, m, key(k))
	}
	if len(fr.all()) != 0 {
		t.Fatalf("stray keys deleted something: %v", fr.all())
	}
	m = run(t, m, key("y"))
	if got := strings.Join(fr.all(), ","); got != "web_empty" {
		t.Fatalf("deleted: %q", got)
	}
}

func TestVolumeWithDataIsDeletedOnlyAfterItsExactName(t *testing.T) {
	m, fr, _ := delHarness(t)
	m = inList(t, m)
	m = selectVolume(t, m, "vscode")
	m = run(t, m, key("d"))
	m = run(t, m, key("y")) // a letter, not a confirmation
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if len(fr.all()) != 0 || !strings.Contains(flatten(m.View()), "doesn't match") {
		t.Fatalf("deleted=%v\n%s", fr.all(), m.View())
	}
	m = run(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m = typed(t, m, "vscod")
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if len(fr.all()) != 0 {
		t.Fatal("a near miss deletes nothing")
	}
	m = typed(t, m, "e")
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if got := strings.Join(fr.all(), ","); got != "vscode" {
		t.Fatalf("deleted: %q", got)
	}
}

func TestSeveralVolumesWithDataNeedTheCountEndToEnd(t *testing.T) {
	m, fr, _ := delHarness(t)
	m = inList(t, m)
	m = run(t, m, key("a")) // 7 unused volumes
	m = run(t, m, key("d"))
	m = typed(t, m, "6")
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if len(fr.all()) != 0 {
		t.Fatal("the wrong count deletes nothing")
	}
	m = run(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m = typed(t, m, "7")
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if len(fr.all()) != 7 {
		t.Fatalf("deleted %d: %v", len(fr.all()), fr.all())
	}
	for _, n := range fr.all() {
		if n == "web_cache" {
			t.Fatal("a volume in use was sent for deletion")
		}
	}
}

func TestCancelKeepsTheMarksAndDeletesNothing(t *testing.T) {
	m, fr, _ := delHarness(t)
	m = inList(t, m)
	m = run(t, m, key("a"))
	m = run(t, m, key("d"))
	m = typed(t, m, "7")
	m = run(t, m, key("esc"))
	if m.modal != nil || len(fr.all()) != 0 || len(m.vols.table.marked) != 7 {
		t.Fatalf("modal=%v deleted=%v marks=%d", m.modal != nil, fr.all(), len(m.vols.table.marked))
	}
}

// ---- 4.4 / 4.5 execution -----------------------------------------------------------

func TestSuccessfulDeletionShowsTheResultFreesSpaceAndRefreshes(t *testing.T) {
	m, _, fv := delHarness(t)
	m = inList(t, m)
	m = selectVolume(t, m, "vscode")
	m = run(t, m, key("d"))
	m = typed(t, m, "vscode")
	before := fv.count()
	// The volume is gone from Docker afterwards.
	var left []compose.Volume
	for _, v := range fv.vols {
		if v.Name != "vscode" {
			left = append(left, v)
		}
	}
	fv.vols = left
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	card, ok := m.modal.(*infoModal)
	if !ok || card.title != "Deleted 1 volume(s)" {
		t.Fatalf("result card: %T %+v", m.modal, m.modal)
	}
	v := flatten(m.View())
	for _, want := range []string{"Space freed: 737MB", "Removed:", "vscode 737MB"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	if fv.count() <= before {
		t.Fatal("the list must refresh so the volume disappears")
	}
	if _, still := volByNameUI(m.vols.table.all)["vscode"]; still {
		t.Fatal("the deleted volume should be gone from the list")
	}
	if len(m.log) != 1 || !strings.Contains(m.log[0].Command, "docker volume rm vscode") {
		t.Fatalf("every command is logged: %+v", m.log)
	}
	if m.busy != 0 || m.vols.deleting.active {
		t.Fatalf("state leaked: busy=%d %+v", m.busy, m.vols.deleting)
	}
	golden(t, "volume_result_ok", m.View()+"\n")
}

func volByNameUI(rows []volRow) map[string]volRow {
	out := map[string]volRow{}
	for _, r := range rows {
		out[r.Vol.Name] = r
	}
	return out
}

func TestPartialDeletionListsSkipsWithReasonsAndKeepsTheirMarks(t *testing.T) {
	m, fr, _ := delHarness(t)
	fr.outcomes["litellm_postgres-data"] = compose.Skipped
	fr.reasons["litellm_postgres-data"] = "It is in use by a container now, so it was left alone."
	fr.outcomes["web_empty"] = compose.Failed
	fr.reasons["web_empty"] = "Docker could not remove it."
	m = inList(t, m)
	m = run(t, m, key("a"))
	m = run(t, m, key("d"))
	m = typed(t, m, "7")
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	card := m.modal.(*infoModal)
	if !strings.Contains(card.title, "5") || !strings.Contains(card.title, "1 failed") {
		t.Fatalf("title: %q", card.title)
	}
	v := flatten(m.View())
	for _, want := range []string{
		"Skipped, left as they were:", "litellm_postgres-data: It is in use by a container now",
		"Failed:", "web_empty: Docker could not remove it.",
		"Volumes that were not deleted are still marked.",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	if !m.vols.table.marked["litellm_postgres-data"] || !m.vols.table.marked["web_empty"] {
		t.Fatal("volumes that were not deleted stay marked")
	}
	if m.vols.table.marked["vscode"] || m.vols.table.marked["fabric3-workspace"] {
		t.Fatalf("only volumes actually deleted are unmarked: %v", m.vols.table.marked)
	}
	golden(t, "volume_result_partial", m.View()+"\n")
}

func TestNothingDeletedSaysSo(t *testing.T) {
	m, fr, _ := delHarness(t)
	fr.outcomes["web_empty"] = compose.Skipped
	fr.reasons["web_empty"] = "It no longer exists."
	m = inList(t, m)
	m = selectVolume(t, m, "web_empty")
	m = run(t, m, key("d"))
	m = run(t, m, key("y"))
	if card := m.modal.(*infoModal); card.title != "Nothing was deleted" {
		t.Fatalf("title: %q", card.title)
	}
	if strings.Contains(flatten(m.View()), "Space freed") {
		t.Fatal("no space was freed")
	}
}

func TestSpaceFreedCountsOnlyWhatWasActuallyRemoved(t *testing.T) {
	m, fr, _ := delHarness(t)
	fr.outcomes["vscode"] = compose.Skipped
	fr.reasons["vscode"] = "in use"
	m = inList(t, m)
	m = selectVolume(t, m, "vscode")
	m = run(t, m, key(" "))
	m = selectVolume(t, m, "litellm_postgres-data")
	m = run(t, m, key(" "))
	m = run(t, m, key("d"))
	m = typed(t, m, "2")
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	v := flatten(m.View())
	if !strings.Contains(v, "Space freed: 69MB") || strings.Contains(v, "Space freed: 806MB") {
		t.Fatalf("freed must be measured, not assumed:\n%s", v)
	}
}

func TestDeletionIsAsyncAndBlocksEveryOtherAction(t *testing.T) {
	m, fr, _ := delHarness(t)
	fr.block = make(chan struct{})
	m = inList(t, m)
	m = selectVolume(t, m, "web_empty")
	m = run(t, m, key("d"))
	nm, cmd := m.Update(key("y"))
	m = nm.(Model)
	nm, cmd = m.Update(cmd().(tea.Msg)) // startDeleteMsg -> the work
	m = nm.(Model)
	if cmd == nil || !m.vols.deleting.active || m.busy != 1 {
		t.Fatalf("deletion should be running: %+v busy=%d", m.vols.deleting, m.busy)
	}
	if v := m.View(); !strings.Contains(v, "working: deleting 1 volume") {
		t.Fatalf("progress not shown:\n%s", v)
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()

	nm, _ = m.Update(key("down")) // the UI still answers
	m = nm.(Model)
	_ = m.View()
	for _, k := range []string{"d", " ", "a"} {
		nm, c := m.Update(key(k))
		m = nm.(Model)
		if c != nil {
			t.Errorf("%q started something during a deletion", k)
		}
		if !strings.Contains(m.notice.text, "deletion is running") {
			t.Errorf("%q: expected the busy message, got %q", k, m.notice.text)
		}
		m.notice = notice{}
	}
	for _, k := range []string{"f", "F", "W"} { // container-side actions: refused everywhere
		nm, c := m.Update(key(k))
		m = nm.(Model)
		if c != nil {
			t.Errorf("%q started a command during a deletion", k)
		}
	}
	if got := fr.all(); len(got) != 1 || got[0] != "web_empty" {
		t.Fatalf("only the confirmed volume is ever asked for: %v", got)
	}
	close(fr.block)
	m = run(t, m, <-done)
	if m.busy != 0 || m.vols.deleting.active {
		t.Fatal("state should clear")
	}
}

func TestOtherFlowsRefuseWhileADeletionRuns(t *testing.T) {
	m, _, _, _ := wipeHarness(t, true)
	m = m.WithRemover(&fakeRemover{}).WithVolumes(&fakeVolumes{vols: sampleVolumes()})
	m.vols.deleting = deleteRun{active: true}
	for _, k := range []string{"F", "W", "d", "D", "r", "s"} {
		nm, c := m.Update(key(k))
		if c != nil {
			t.Errorf("%q started a command during a deletion", k)
		}
		_ = nm
	}
	nm, c := m.Update(startPlanMsg{plan: compose.Plan{Steps: []compose.Step{{Kind: compose.StepPull, Service: "x"}}}})
	if c != nil || nm.(Model).running.active {
		t.Fatal("a plan must not start during a deletion")
	}
	nm, c = m.Update(startWipeMsg{plan: compose.Plan{Steps: []compose.Step{{Kind: compose.StepDown}}}})
	if c != nil || nm.(Model).wipeRun.active {
		t.Fatal("a wipe must not start during a deletion")
	}
}

func TestPruneNeverAppearsInAnyCommandTheDeletionIssues(t *testing.T) {
	m, _, _ := delHarness(t)
	m = inList(t, m)
	m = run(t, m, key("a"))
	m = run(t, m, key("d"))
	m = typed(t, m, "7")
	m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	for _, e := range m.log {
		if strings.Contains(e.Command, "prune") {
			t.Fatalf("prune must never be used: %s", e.Command)
		}
		if !strings.HasPrefix(e.Command, "docker volume rm ") {
			t.Fatalf("only `docker volume rm NAME` may be issued: %s", e.Command)
		}
	}
}

func TestDeleteUnavailableWithoutARemover(t *testing.T) {
	m, _ := volHarness(t) // no WithRemover
	m = inList(t, m)
	m = run(t, m, key("d"))
	if !strings.Contains(m.notice.text, "unavailable") || m.modal != nil {
		t.Fatalf("notice=%q", m.notice.text)
	}
}

func TestStrayDeleteResultsAreIgnored(t *testing.T) {
	m, _, _ := delHarness(t)
	nm, c := m.Update(startDeleteMsg{})
	if c != nil || nm.(Model).vols.deleting.active {
		t.Fatal("an empty delete must not start")
	}
}
