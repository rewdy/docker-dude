package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/theme"
)

// ---- 4.1 marks ---------------------------------------------------------------

func selectedIn(tb *volumeTable, name string) {
	for range 40 {
		if tb.sel == name {
			return
		}
		tb.move(1)
	}
}

func TestMarkToggleAndRefuseVolumesInUse(t *testing.T) {
	tb := newVolTable()
	selectedIn(tb, "vscode")
	if msg := tb.toggleMark(); msg != "" || !tb.marked["vscode"] {
		t.Fatalf("msg=%q marked=%v", msg, tb.marked)
	}
	if msg := tb.toggleMark(); msg != "" || tb.marked["vscode"] {
		t.Fatal("marking again unmarks")
	}

	selectedIn(tb, "web_cache") // in use
	msg := tb.toggleMark()
	if tb.marked["web_cache"] {
		t.Fatal("a volume in use must never be marked")
	}
	if !strings.Contains(msg, "web_cache is in use") || !strings.Contains(msg, "Remove that container first") {
		t.Fatalf("the refusal must say why: %q", msg)
	}
}

func TestMarkRefusesAVolumeWhoseUsageIsUnknown(t *testing.T) {
	tb := newVolumeTable()
	tb.setVolumes([]compose.Volume{{Name: "x"}}, nil) // UsageKnown false
	selectedIn(tb, "x")
	msg := tb.toggleMark()
	if tb.marked["x"] || !strings.Contains(msg, "did not say") {
		t.Fatalf("unknown usage must not be offered for deletion: %q %v", msg, tb.marked)
	}
}

func TestMarkAllUnusedTakesOnlyListedUnusedVolumes(t *testing.T) {
	tb := newVolTable()
	n := tb.markAllUnused()
	if n != 7 || len(tb.marked) != 7 {
		t.Fatalf("n=%d marked=%d", n, len(tb.marked))
	}
	if tb.marked["web_cache"] {
		t.Fatal("a volume in use must not be marked")
	}
	if tb.markAllUnused() != 0 {
		t.Fatal("marking again adds nothing")
	}

	tb2 := newVolTable()
	tb2.cycleFilter()
	tb2.cycleFilter() // anonymous
	if n := tb2.markAllUnused(); n != 2 {
		t.Fatalf("mark-all respects the filter: %d", n)
	}
	if tb2.marked["vscode"] {
		t.Fatal("a volume the filter hides must not be marked")
	}
}

func TestClearMarks(t *testing.T) {
	tb := newVolTable()
	tb.markAllUnused()
	if n := tb.clearMarks(); n != 7 || len(tb.marked) != 0 {
		t.Fatalf("cleared %d, left %d", n, len(tb.marked))
	}
}

func TestMarkWithNothingSelected(t *testing.T) {
	tb := newVolumeTable()
	tb.setVolumes(nil, nil)
	if msg := tb.toggleMark(); !strings.Contains(msg, "No volume") {
		t.Fatalf("msg=%q", msg)
	}
}

func TestHiddenMarksAreCountedAndExcludedFromTheTarget(t *testing.T) {
	tb := newVolTable()
	tb.marked["vscode"], tb.marked["fabric3-workspace"] = true, true
	tb.cycleFilter()
	tb.cycleFilter() // anonymous hides both
	if tb.hiddenMarks() != 2 {
		t.Fatalf("hidden: %d", tb.hiddenMarks())
	}
	tgt := tb.target()
	if len(tgt.rows) != 0 || !strings.Contains(tgt.why, "2 marked volume(s) are hidden") {
		t.Fatalf("the user must never delete what they cannot see: %+v", tgt)
	}
	tb.cycleFilter() // back to a filter that shows them
	tb.cycleFilter()
	tb.cycleFilter()
	if tb.filter != filterAll {
		t.Fatalf("setup: filter=%v", tb.filter)
	}
	if tgt := tb.target(); len(tgt.rows) != 2 {
		t.Fatalf("marks come back when the volumes are listed again: %+v", tgt)
	}
}

// ---- 4.2 the delete target -----------------------------------------------------

func TestTargetIsTheMarkedSetOtherwiseTheSelectedVolume(t *testing.T) {
	tb := newVolTable()
	selectedIn(tb, "vscode")
	if tgt := tb.target(); len(tgt.rows) != 1 || tgt.rows[0].Vol.Name != "vscode" {
		t.Fatalf("nothing marked: the selected volume. got %+v", tgt)
	}
	tb.marked["litellm_postgres-data"], tb.marked["web_empty"] = true, true
	tgt := tb.target()
	if len(tgt.rows) != 2 {
		t.Fatalf("marked volumes win over the selection: %+v", tgt)
	}
	for _, r := range tgt.rows {
		if r.Vol.Name == "vscode" {
			t.Fatal("the selected volume is not added to a marked set")
		}
	}
}

func TestTargetRefusesAnInUseSelectionWithAReason(t *testing.T) {
	tb := newVolTable()
	selectedIn(tb, "web_cache")
	tgt := tb.target()
	if len(tgt.rows) != 0 || !strings.Contains(tgt.why, "in use") {
		t.Fatalf("got %+v", tgt)
	}
}

func TestTargetWithNothingToDelete(t *testing.T) {
	tb := newVolumeTable()
	tb.setVolumes(nil, nil)
	if tgt := tb.target(); len(tgt.rows) != 0 || tgt.why == "" {
		t.Fatalf("got %+v", tgt)
	}
}

// ---- 4.3 the three tiers ------------------------------------------------------

func TestTierScalesWithTheDataAtRisk(t *testing.T) {
	empty := compose.Volume{Name: "e", Size: sz(0)}
	data := compose.Volume{Name: "d", Size: sz(5)}
	unknown := compose.Volume{Name: "u"}
	cases := []struct {
		name string
		vols []compose.Volume
		want Tier
	}{
		{"one empty", []compose.Volume{empty}, TierKeypress},
		{"several, all empty", []compose.Volume{empty, empty, empty}, TierKeypress},
		{"one with data", []compose.Volume{data}, TierName},
		{"one with an unknown size", []compose.Volume{unknown}, TierName},
		{"several, one with data", []compose.Volume{empty, data}, TierCount},
		{"several, one unknown", []compose.Volume{empty, unknown}, TierCount},
		{"several, all with data", []compose.Volume{data, data}, TierCount},
	}
	for _, c := range cases {
		if got := tierFor(c.vols); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func rowsOf(vols ...compose.Volume) []volRow {
	out := make([]volRow, len(vols))
	for i, v := range vols {
		v.UsageKnown = true
		out[i] = volRow{Vol: v, Status: compose.Classify(v, nil)}
	}
	return out
}

func confirmFor(rows []volRow) (*volumeConfirm, *[]string) {
	var ran []string
	c := newVolumeConfirm(rows, func(rs []volRow) tea.Cmd {
		for _, r := range rs {
			ran = append(ran, r.Vol.Name)
		}
		return nil
	})
	return c, &ran
}

func typeInto(c *volumeConfirm, s string) {
	for _, r := range s {
		c.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func TestEmptyVolumesNeedOnlyAKeypress(t *testing.T) {
	c, ran := confirmFor(rowsOf(compose.Volume{Name: "a", Size: sz(0)}, compose.Volume{Name: "b", Size: sz(0)}))
	if c.tier != TierKeypress {
		t.Fatalf("tier %v", c.tier)
	}
	for _, k := range []string{"x", "enter", "q"} {
		c.update(key(k))
	}
	if len(*ran) != 0 {
		t.Fatal("stray keys must not confirm")
	}
	if m, _ := c.update(key("y")); m != nil || strings.Join(*ran, ",") != "a,b" {
		t.Fatalf("y confirms: ran=%v", *ran)
	}
}

func TestOneVolumeWithDataNeedsItsExactName(t *testing.T) {
	c, ran := confirmFor(rowsOf(compose.Volume{Name: "orders_db", Size: sz(5_000_000)}))
	if c.tier != TierName || c.answer != "orders_db" {
		t.Fatalf("tier=%v answer=%q", c.tier, c.answer)
	}
	// `y` and enter-on-empty must not confirm a typed prompt.
	c.update(key("y"))
	if c.typed != "y" || len(*ran) != 0 {
		t.Fatalf("y is just a letter here: typed=%q ran=%v", c.typed, *ran)
	}
	c.update(tea.KeyMsg{Type: tea.KeyCtrlU})
	c.update(tea.KeyMsg{Type: tea.KeyEnter})
	if len(*ran) != 0 || !c.mismatch {
		t.Fatal("enter with nothing typed runs nothing and says so")
	}
	for _, wrong := range []string{"orders_d", "ORDERS_DB", "orders_db ", "orders-db"} {
		c.update(tea.KeyMsg{Type: tea.KeyCtrlU})
		typeInto(c, strings.TrimSuffix(wrong, " "))
		if strings.HasSuffix(wrong, " ") {
			c.update(tea.KeyMsg{Type: tea.KeySpace})
		}
		c.update(tea.KeyMsg{Type: tea.KeyEnter})
		if len(*ran) != 0 {
			t.Fatalf("%q ran the deletion", wrong)
		}
	}
	c.update(tea.KeyMsg{Type: tea.KeyCtrlU})
	typeInto(c, "orders_db")
	if m, _ := c.update(tea.KeyMsg{Type: tea.KeyEnter}); m != nil || len(*ran) != 1 {
		t.Fatalf("the exact name confirms: ran=%v", *ran)
	}
}

func TestSeveralVolumesWithDataNeedTheCount(t *testing.T) {
	c, ran := confirmFor(rowsOf(
		compose.Volume{Name: "a", Size: sz(10)}, compose.Volume{Name: "b", Size: sz(0)}, compose.Volume{Name: "c", Size: sz(20)}))
	if c.tier != TierCount || c.answer != "3" {
		t.Fatalf("tier=%v answer=%q", c.tier, c.answer)
	}
	for _, wrong := range []string{"2", "4", "three", "30", ""} {
		c.update(tea.KeyMsg{Type: tea.KeyCtrlU})
		typeInto(c, wrong)
		c.update(tea.KeyMsg{Type: tea.KeyEnter})
		if len(*ran) != 0 {
			t.Fatalf("%q ran the deletion", wrong)
		}
	}
	c.update(tea.KeyMsg{Type: tea.KeyCtrlU})
	typeInto(c, "3")
	c.update(tea.KeyMsg{Type: tea.KeyEnter})
	if strings.Join(*ran, ",") != "a,b,c" {
		t.Fatalf("ran=%v", *ran)
	}
}

func TestUnknownSizeIsTreatedAsData(t *testing.T) {
	c, _ := confirmFor(rowsOf(compose.Volume{Name: "mystery"}))
	if c.tier != TierName {
		t.Fatalf("guessing 'empty' is the dangerous direction: tier=%v", c.tier)
	}
}

func TestCancelNeverDeletes(t *testing.T) {
	for _, rows := range [][]volRow{
		rowsOf(compose.Volume{Name: "e", Size: sz(0)}),
		rowsOf(compose.Volume{Name: "d", Size: sz(9)}),
		rowsOf(compose.Volume{Name: "a", Size: sz(9)}, compose.Volume{Name: "b", Size: sz(9)}),
	} {
		c, ran := confirmFor(rows)
		typeInto(c, rows[0].Vol.Name)
		if m, _ := c.update(key("esc")); m != nil || len(*ran) != 0 {
			t.Fatalf("esc must cancel without deleting: ran=%v", *ran)
		}
	}
	c, ran := confirmFor(rowsOf(compose.Volume{Name: "e", Size: sz(0)}))
	if m, _ := c.update(key("n")); m != nil || len(*ran) != 0 {
		t.Fatal("n cancels the keypress tier")
	}
}

func TestVolumeTypedPromptEditing(t *testing.T) {
	c, _ := confirmFor(rowsOf(compose.Volume{Name: "db", Size: sz(5)}))
	typeInto(c, "dbx")
	c.update(tea.KeyMsg{Type: tea.KeyBackspace})
	if c.typed != "db" {
		t.Fatalf("typed=%q", c.typed)
	}
	c.update(tea.KeyMsg{Type: tea.KeyCtrlU})
	c.update(tea.KeyMsg{Type: tea.KeyBackspace}) // empty: must not panic
	c.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'é'}})
	c.update(tea.KeyMsg{Type: tea.KeyBackspace})
	if c.typed != "" {
		t.Fatalf("a multibyte character deletes whole: %q", c.typed)
	}
}

func TestStoppedStackWarningNamesTheStack(t *testing.T) {
	rows := []volRow{
		{Vol: compose.Volume{Name: "litellm_db", Owner: "litellm", Size: sz(9), UsageKnown: true}, Status: compose.VolUnusedStackDown},
		{Vol: compose.Volume{Name: "other", Owner: "web", Size: sz(9), UsageKnown: true}, Status: compose.VolUnused},
	}
	if got := downStacks(rows); len(got) != 1 || got[0] != "litellm" {
		t.Fatalf("downStacks: %v", got)
	}
	v := flatten(newVolumeConfirm(rows, nil).view(100, 30, theme.Unicode))
	if !strings.Contains(v, "Belongs to a stack that is down: litellm") || !strings.Contains(v, "Starting it again will begin empty") {
		t.Fatalf("the warning must name the stack:\n%s", v)
	}
	if strings.Contains(flatten(newVolumeConfirm(rows[1:], nil).view(100, 30, theme.Unicode)), "stack that is down") {
		t.Fatal("no warning when no volume belongs to a down stack")
	}
}

func TestConfirmationHintsFollowTheTier(t *testing.T) {
	key1 := func(c *volumeConfirm) string {
		var ks []string
		for _, h := range c.hints() {
			ks = append(ks, h.key+" "+h.label)
		}
		return strings.Join(ks, "|")
	}
	empty := newVolumeConfirm(rowsOf(compose.Volume{Name: "e", Size: sz(0)}), nil)
	if got := key1(empty); !strings.Contains(got, "y delete") || strings.Contains(got, "enter") {
		t.Fatalf("keypress tier: %s", got)
	}
	data := newVolumeConfirm(rowsOf(compose.Volume{Name: "d", Size: sz(9)}), nil)
	if got := key1(data); !strings.Contains(got, "enter confirm") || strings.Contains(got, "y delete") {
		t.Fatalf("typed tier must not advertise y: %s", got)
	}
}

func TestConfirmationShowsTheListTheTotalAndThePromptPerTier(t *testing.T) {
	cases := []struct {
		name  string
		rows  []volRow
		wants []string
	}{
		{"keypress", rowsOf(compose.Volume{Name: "e", Size: sz(0)}),
			[]string{"Delete 1 volume?", "This frees 0B and cannot be undone.", "Every volume listed is empty"}},
		{"name", rowsOf(compose.Volume{Name: "orders", Owner: "shop", Size: sz(2_000_000)}),
			[]string{"Delete 1 volume?", "frees 2MB", "orders 2MB (shop)", `Type its name "orders"`, "> _"}},
		{"count", rowsOf(compose.Volume{Name: "a", Size: sz(1_000_000)}, compose.Volume{Name: "b", Size: sz(3_000_000)}),
			[]string{"Delete 2 volumes?", "frees 4MB", "Type the number of volumes (2)", "At least one of these holds data"}},
		{"unknown total", rowsOf(compose.Volume{Name: "a", Size: sz(1_000_000)}, compose.Volume{Name: "m"}),
			[]string{"frees 1MB+ (1 unknown)"}},
	}
	for _, c := range cases {
		v := flatten(newVolumeConfirm(c.rows, nil).view(110, 30, theme.Unicode))
		for _, w := range c.wants {
			if !strings.Contains(v, w) {
				t.Errorf("%s: missing %q:\n%s", c.name, w, v)
			}
		}
	}
}

// On a short terminal the list shrinks; the warning and the prompt must not.
func TestPromptAndWarningSurviveShortTerminals(t *testing.T) {
	var vols []compose.Volume
	for i := range 30 {
		vols = append(vols, compose.Volume{Name: "vol-" + string(rune('a'+i%26)) + string(rune('a'+i/26)), Size: sz(int64(1000 + i)), Owner: "gone"})
	}
	rows := rowsOf(vols...)
	for i := range rows {
		rows[i].Status = compose.VolUnusedStackDown
	}
	for _, h := range []int{30, 20, 16, 14} {
		c := newVolumeConfirm(rows, nil)
		typeInto(c, "12")
		v := flatten(c.view(100, h, theme.Unicode))
		for _, want := range []string{"Type the number of volumes (30)", "> 12_", "cannot be undone", "stack that is down"} {
			if !strings.Contains(v, want) {
				t.Errorf("height %d: %q pushed off screen:\n%s", h, want, c.view(100, h, theme.Unicode))
			}
		}
		if lines := strings.Count(c.view(100, h, theme.Unicode), "\n") + 1; lines > h {
			t.Errorf("height %d: %d lines overflow", h, lines)
		}
	}
	c := newVolumeConfirm(rows, nil)
	if !strings.Contains(flatten(c.view(100, 16, theme.Unicode)), "more: down to scroll") {
		t.Error("a long list does not say how many targets are hidden")
	}
	for range 40 {
		_, _ = c.update(tea.KeyMsg{Type: tea.KeyDown})
	}
	if !strings.Contains(flatten(c.view(100, 16, theme.Unicode)), rows[len(rows)-1].Vol.Name) {
		t.Error("the last target cannot be reached by scrolling")
	}
}
