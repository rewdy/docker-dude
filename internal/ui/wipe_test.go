package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/runner"
)

// fakeWipe serves canned sizes, sharing and dry-run information.
type fakeWipe struct{ info compose.WipeInfo }

func (f *fakeWipe) Info(context.Context, compose.Stack, []compose.ServiceImage) compose.WipeInfo {
	return f.info
}

func wipeInfo(volumes bool) compose.WipeInfo {
	info := compose.WipeInfo{
		Sizes: compose.Sizes{
			Images:          compose.Size{Bytes: 800_000_000, Known: true},
			ImageCount:      3,
			Volumes:         compose.Size{Known: true},
			VolumeListKnown: true,
			BuildCache:      compose.Size{Bytes: 3_476_000_000, Known: true},
		},
		Elsewhere: map[string][]string{},
		Preview: compose.Preview{
			Remove:  []compose.Item{{Kind: "Container", Name: "p-api-1"}, {Kind: "Container", Name: "p-redis-1"}},
			Kept:    []compose.Item{{Kind: "Network", Name: "shared"}},
			Reasons: map[compose.Item]string{{Kind: "Network", Name: "shared"}: "still in use by something outside this stack"},
		},
	}
	if volumes {
		info.Sizes.Volumes = compose.Size{Bytes: 2_000_000, Known: true}
		info.Sizes.VolumeList = []string{"vylor-chat-api_data"}
		info.PreviewVolumes = info.Preview
		info.PreviewVolumes.Remove = append(append([]compose.Item{}, info.Preview.Remove...), compose.Item{Kind: "Volume", Name: "vylor-chat-api_data"})
		info.PreviewVolumes.WithVolumes = true
	}
	return info
}

func wipeHarness(t *testing.T, volumes bool) (Model, *fakeActions, *fakeImages, *fakeWipe) {
	t.Helper()
	m, fa, fi, _ := freshHarness(t)
	fw := &fakeWipe{info: wipeInfo(volumes)}
	return m.WithWipe(fw), fa, fi, fw
}

func openWizard(t *testing.T, m Model) Model {
	t.Helper()
	m = run(t, m, key("W"))
	if _, ok := m.modal.(*wizard); !ok {
		t.Fatalf("wizard not open; modal=%T notice=%+v", m.modal, m.notice)
	}
	return m
}

func wiz(m Model) *wizard { return m.modal.(*wizard) }

func tick(t *testing.T, m Model, option int) Model {
	t.Helper()
	for wiz(m).cursor != option {
		if wiz(m).cursor < option {
			m = run(t, m, key("down"))
		} else {
			m = run(t, m, key("up"))
		}
	}
	return run(t, m, key(" "))
}

func wipeSteps(fa *fakeActions) []string { return steps(fa) }

// ---- 5.3 modal ------------------------------------------------------------

func TestWizardOpensWithDocumentedDefaults(t *testing.T) {
	m, fa, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)
	w := wiz(m).wipe
	if w.Images || w.Volumes || w.BuildCache || !w.Start {
		t.Fatalf("defaults: containers always, others unticked, start ticked: %+v", w)
	}
	if len(wipeSteps(fa)) != 0 || len(fa.called()) != 0 {
		t.Fatalf("opening the wizard must run nothing: %v", fa.called())
	}
	v := flatten(m.View())
	for _, want := range []string{
		"Fresh start: vylor-chat-api",
		"[x] Containers and networks - always removed",
		"[ ] Images - 800MB in 3 image(s)",
		"[ ] Volumes - 2MB in 1 volume(s)",
		"[ ] Build cache - 3.5GB, shared by EVERY project",
		"[x] Start the stack again",
		"Removal dry run: Container p-api-1",
		"Left alone: Network shared",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	golden(t, "wizard_open", m.View()+"\n")
}

func TestWizardTickUpdatesPlanPreviewImmediately(t *testing.T) {
	m, _, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)

	before := flatten(m.View())
	if strings.Contains(before, "image rm") || strings.Contains(before, "builder prune") || strings.Contains(before, "down -v") {
		t.Fatalf("nothing ticked yet:\n%s", before)
	}
	m = tick(t, m, optImages)
	m = tick(t, m, optVolumes)
	m = tick(t, m, optCache)
	after := flatten(m.View())
	for _, want := range []string{"image rm", "down -v", "builder prune -f", "[x] Images", "[x] Volumes", "[x] Build cache", "Removal dry run: Container p-api-1, Container p-redis-1, Volume vylor-chat-api_data"} {
		if !strings.Contains(after, want) {
			t.Errorf("preview did not update, missing %q:\n%s", want, after)
		}
	}
	m = tick(t, m, optStart) // untick start
	if strings.Contains(flatten(m.View()), "up -d") {
		t.Fatalf("a stack that stays down is not started:\n%s", m.View())
	}
}

func TestWizardVolumesOptionDisabledWhenStackHasNone(t *testing.T) {
	m, _, _, _ := wipeHarness(t, false)
	m = openWizard(t, m)
	m = tick(t, m, optVolumes)
	if wiz(m).wipe.Volumes {
		t.Fatal("a stack without volumes cannot have the option ticked")
	}
	v := flatten(m.View())
	if !strings.Contains(v, "[-] Volumes - none for this stack") {
		t.Fatalf("disabled state not shown:\n%s", v)
	}
}

func TestWizardShowsUnknownSizesAndStaysUsable(t *testing.T) {
	m, _, _, fw := wipeHarness(t, true)
	fw.info.Sizes.Images = compose.Size{}
	fw.info.Sizes.BuildCache = compose.Size{}
	fw.info.Sizes.Volumes = compose.Size{}
	m = openWizard(t, m)
	v := flatten(m.View())
	for _, want := range []string{"Images - unknown in 3", "Volumes - unknown in 1", "Build cache - unknown, shared by EVERY project"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	m = tick(t, m, optImages)
	if !wiz(m).wipe.Images {
		t.Fatal("an unknown size must not disable the option")
	}
}

func TestWizardBuildCacheWarningInCautionStyle(t *testing.T) {
	m, _, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)
	v := flatten(m.View())
	for _, want := range []string{"shared by EVERY project on this machine", "Clearing it slows the next build of all of them."} {
		if !strings.Contains(v, want) {
			t.Fatalf("scope warning missing %q:\n%s", want, m.View())
		}
	}
}

func TestWizardKeptImagesAreListedWithReason(t *testing.T) {
	m, _, _, fw := wipeHarness(t, true)
	fw.info.Elsewhere = map[string][]string{"sha256:redis": {"other-redis-1"}}
	m = openWizard(t, m)
	m = tick(t, m, optImages)
	if v := flatten(m.View()); !strings.Contains(v, "Kept: valkey:8-alpine (in use by other-redis-1)") {
		t.Fatalf("shared image not shown as kept:\n%s", v)
	}
}

func TestWizardCursorSkipsTheAlwaysOnRow(t *testing.T) {
	m, _, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)
	for range 8 {
		m = run(t, m, key("up"))
	}
	if wiz(m).cursor != optImages {
		t.Fatalf("the always-on row is not selectable: cursor=%d", wiz(m).cursor)
	}
	for range 8 {
		m = run(t, m, key("down"))
	}
	if wiz(m).cursor != optStart {
		t.Fatalf("cursor=%d", wiz(m).cursor)
	}
}

func TestWizardEscCancelsAndRunsNothing(t *testing.T) {
	m, fa, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)
	m = tick(t, m, optVolumes)
	m = run(t, m, key("esc"))
	if m.modal != nil || len(fa.called()) != 0 || m.wipeRun.active {
		t.Fatalf("modal=%v calls=%v", m.modal != nil, fa.called())
	}
}

func TestWizardExplainerOpensOverAndReturnsWithChoicesIntact(t *testing.T) {
	m, _, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)
	m = tick(t, m, optVolumes)
	m = run(t, m, key("?"))
	if _, ok := m.modal.(*explainerOver); !ok {
		t.Fatalf("modal=%T", m.modal)
	}
	v := flatten(m.View())
	if !strings.Contains(v, "Fresh start") || !strings.Contains(v, "stack name") {
		t.Fatalf("overview card expected:\n%s", v)
	}
	m = run(t, m, key("right"))
	m = run(t, m, key("esc"))
	w, ok := m.modal.(*wizard)
	if !ok || !w.wipe.Volumes || w.cursor != optVolumes {
		t.Fatalf("choices lost across the explainer: %T %+v", m.modal, m.modal)
	}
}

func TestWizardFitsTheScreen(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {120, 40}, {60, 20}} {
		m, _, _, _ := wipeHarness(t, true)
		m = run(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		m = openWizard(t, m)
		m = tick(t, m, optImages)
		m = tick(t, m, optVolumes)
		m = tick(t, m, optCache)
		if lines := strings.Count(m.View(), "\n") + 1; lines > sz[1] {
			t.Errorf("%dx%d: %d lines overflow", sz[0], sz[1], lines)
		}
		m = run(t, m, key("enter"))
		if lines := strings.Count(m.View(), "\n") + 1; lines > sz[1] {
			t.Errorf("%dx%d confirm: %d lines overflow", sz[0], sz[1], lines)
		}
	}
}

// ---- 5.4 confirmation tiers and pre-flight --------------------------------

func TestContainersOnlyNeedsOneKeypress(t *testing.T) {
	m, fa, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)
	m = tick(t, m, optStart) // containers only, stay down
	m = run(t, m, key("enter"))

	if !wiz(m).confirming || wiz(m).needsName() {
		t.Fatalf("containers only: single keypress tier")
	}
	if len(wipeSteps(fa)) != 0 {
		t.Fatal("nothing runs before the keypress")
	}
	v := flatten(m.View())
	if !strings.Contains(v, "Only containers and networks are removed. Volumes and images are kept.") || !strings.Contains(v, "y run") {
		t.Fatalf("confirm view:\n%s", v)
	}
	m = run(t, m, key("y"))
	if got := strings.Join(wipeSteps(fa), "|"); got != "remove " {
		t.Fatalf("steps: %q", got)
	}
}

func TestAnyDeletionNeedsTheExactStackName(t *testing.T) {
	for _, opt := range []int{optImages, optVolumes, optCache} {
		m, fa, _, _ := wipeHarness(t, true)
		m = openWizard(t, m)
		m = tick(t, m, opt)
		m = run(t, m, key("enter"))
		if !wiz(m).needsName() {
			t.Fatalf("option %d must require the typed name", opt)
		}
		// In a typed prompt "y" is just a letter, so it must not confirm anything.
		m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		if len(wipeSteps(fa)) != 0 {
			t.Fatalf("option %d: ran without the name: %v", opt, wipeSteps(fa))
		}
		m = run(t, m, key("y"))
		if len(wipeSteps(fa)) != 0 || wiz(m).typed != "y" {
			t.Fatalf("option %d: y must be typed, not confirm: typed=%q steps=%v", opt, wiz(m).typed, wipeSteps(fa))
		}
		m = run(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
		m = typeText(t, m, "vylor-chat-api")
		m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		if len(wipeSteps(fa)) == 0 {
			t.Fatalf("option %d: did not run after the exact name", opt)
		}
	}
}

func TestWrongNameRunsNothingAndExplains(t *testing.T) {
	m, fa, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)
	m = tick(t, m, optVolumes)
	m = run(t, m, key("enter"))

	for _, name := range []string{"vylor-chat-ap", "VYLOR-CHAT-API", "vylor-chat-api ", ""} {
		m = run(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
		m = typeText(t, m, strings.TrimSuffix(name, " "))
		if strings.HasSuffix(name, " ") {
			m = run(t, m, tea.KeyMsg{Type: tea.KeySpace})
		}
		m = run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		if len(wipeSteps(fa)) != 0 {
			t.Fatalf("%q ran the plan", name)
		}
	}
	if !strings.Contains(flatten(m.View()), "doesn't match the stack name. Nothing was changed") {
		t.Fatalf("mismatch not explained:\n%s", m.View())
	}
}

func TestEscFromConfirmGoesBackWithChoicesKept(t *testing.T) {
	m, fa, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)
	m = tick(t, m, optVolumes)
	m = run(t, m, key("enter"))
	m = typeText(t, m, "vylor")
	m = run(t, m, key("esc"))

	w := wiz(m)
	if w.confirming || !w.wipe.Volumes || w.typed != "" {
		t.Fatalf("confirming=%v volumes=%v typed=%q", w.confirming, w.wipe.Volumes, w.typed)
	}
	if len(fa.called()) != 0 {
		t.Fatal("nothing may have run")
	}
}

func TestConfirmScreenListsEveryCommandAndWhatIsDeleted(t *testing.T) {
	m, _, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)
	m = tick(t, m, optImages)
	m = tick(t, m, optVolumes)
	m = tick(t, m, optCache)
	m = run(t, m, key("enter"))
	v := flatten(m.View())
	for _, want := range []string{
		"This will run", "down -v", "image rm", "builder prune -f", "up -d",
		"permanently deletes: volumes (your data), images, the build cache for every project",
		`Type "vylor-chat-api" to confirm`,
	} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	golden(t, "wizard_confirm", m.View()+"\n")
}

func TestUnsetVariableBlocksTheWizardBeforeAnythingIsRemoved(t *testing.T) {
	m, fa, fi, _ := wipeHarness(t, true)
	fi.env["vylor-chat-api"] = compose.EnvProblem{Unset: []string{"GITLAB_DEPENDENCY_PROXY"}}
	m = run(t, m, key("W"))

	if m.modal != nil {
		t.Fatal("the wizard must not open with an unset variable")
	}
	for _, want := range []string{"GITLAB_DEPENDENCY_PROXY", "Nothing was removed"} {
		if !strings.Contains(m.notice.text, want) {
			t.Errorf("notice missing %q: %s", want, m.notice.text)
		}
	}
	if !m.notice.isErr || len(fa.called()) != 0 {
		t.Fatalf("calls=%v notice=%+v", fa.called(), m.notice)
	}
}

func TestUnreadableComposeFilesBlockTheWizard(t *testing.T) {
	m, fa, fi, _ := wipeHarness(t, true)
	fi.envErr = errors.New("could not read the compose files: moved")
	m = run(t, m, key("W"))
	if m.modal != nil || !strings.Contains(m.notice.text, "could not be started again") || len(fa.called()) != 0 {
		t.Fatalf("modal=%v notice=%+v calls=%v", m.modal != nil, m.notice, fa.called())
	}
}

func TestWizardNeedsASelectedStackAndASource(t *testing.T) {
	m, _, _ := withActions(t) // no images/wipe sources
	m = run(t, m, key("W"))
	if !strings.Contains(m.notice.text, "unavailable") {
		t.Fatalf("notice: %+v", m.notice)
	}
	be := newBackend()
	be.stacks = nil
	m2, _ := boot(t, be)
	m2 = m2.WithActions(&fakeActions{}).WithImages(&fakeImages{}, newFakeChecker(nil)).WithWipe(&fakeWipe{})
	m2 = run(t, m2, key("W"))
	if !strings.Contains(m2.notice.text, "Select a stack") {
		t.Fatalf("notice: %+v", m2.notice)
	}
}

// ---- 5.5 execution --------------------------------------------------------

func fullWipe(t *testing.T, m Model) Model {
	t.Helper()
	m = openWizard(t, m)
	m = tick(t, m, optImages)
	m = tick(t, m, optVolumes)
	m = tick(t, m, optCache)
	m = run(t, m, key("enter"))
	m = typeText(t, m, "vylor-chat-api")
	return run(t, m, tea.KeyMsg{Type: tea.KeyEnter})
}

func TestFullWipeRunsEveryStepInOrderAndLogsThem(t *testing.T) {
	m, fa, _, _ := wipeHarness(t, true)
	m = fullWipe(t, m)

	got := wipeSteps(fa)
	if got[0] != "remove " || got[len(got)-1] != "recreate " {
		t.Fatalf("down first, up last: %v", got)
	}
	var order []string
	for _, e := range m.log {
		order = append(order, e.Command)
	}
	joined := strings.Join(order, "\n")
	for _, want := range []string{"down -v", "docker image rm", "docker builder prune -f", "up -d"} {
		if !strings.Contains(joined, want) {
			t.Errorf("log missing %q:\n%s", want, joined)
		}
	}
	if m.wipeRun.active || m.busy != 0 {
		t.Fatalf("state leaked: %+v busy=%d", m.wipeRun, m.busy)
	}
	card, ok := m.modal.(*infoModal)
	if !ok || card.title != "Fresh start finished" {
		t.Fatalf("result card: %T %+v", m.modal, m.modal)
	}
	v := flatten(m.View())
	if !strings.Contains(v, "The stack was started again on fresh images.") {
		t.Fatalf("result:\n%s", v)
	}
}

func TestWipeWithoutStartSaysTheStackIsDownAndHowToStartIt(t *testing.T) {
	m, _, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)
	m = tick(t, m, optStart)
	m = run(t, m, key("enter"))
	m = run(t, m, key("y"))

	v := flatten(m.View())
	if !strings.Contains(v, "The stack is down and will no longer appear in the stack list") {
		t.Fatalf("result:\n%s", v)
	}
	if !strings.Contains(v, "docker compose -p vylor-chat-api") || !strings.Contains(v, "up -d") {
		t.Fatalf("the command to bring it back must carry the stack's files:\n%s", v)
	}
}

func TestFailureMidwayStopsReportsAndSaysTheStackIsDown(t *testing.T) {
	m, fa, _, _ := wipeHarness(t, true)
	fa.stepResults = map[string]runner.Result{
		"pull redis": {ExitCode: 1, Err: errors.New("x"), Stderr: "pull access denied\nmore"},
	}
	m = fullWipe(t, m)

	got := strings.Join(wipeSteps(fa), "|")
	if strings.Contains(got, "recreate") {
		t.Fatalf("nothing may run after a failed pull: %s", got)
	}
	card, ok := m.modal.(*infoModal)
	if !ok || !strings.Contains(card.title, "stopped at") {
		t.Fatalf("result card: %T %+v", m.modal, m.modal)
	}
	v := flatten(m.View())
	for _, want := range []string{
		"Completed:", "Failed:", "Not run:", "pull redis",
		"The stack is currently DOWN",
		"start it again with: docker compose -p vylor-chat-api -f /w/api/compose.yml --project-directory /w/api up -d",
		"pull access denied",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "press W") {
		t.Error("recovery must not point at whatever stack is now selected")
	}
	m.stacks.sel = 1 // the cursor may have moved after the stack left the list
	if !strings.Contains(flatten(m.View()), "docker compose -p vylor-chat-api -f /w/api/compose.yml") {
		t.Error("the recovery command must still name the original stack")
	}
	if m.wipeRun.active || m.busy != 0 {
		t.Fatalf("state leaked")
	}
	last := m.log[len(m.log)-1]
	if last.OK || !strings.Contains(last.Command, "pull redis") {
		t.Fatalf("failed command must be logged: %+v", last)
	}
	golden(t, "wizard_failed_midway", m.View()+"\n")
}

func TestFailureOfTheFirstStepRemovedNothing(t *testing.T) {
	m, fa, _, _ := wipeHarness(t, true)
	fa.stepResults = map[string]runner.Result{
		"remove ": {ExitCode: 1, Err: errors.New("x"), Stderr: "Cannot connect to the Docker daemon"},
	}
	m = fullWipe(t, m)
	if got := strings.Join(wipeSteps(fa), "|"); got != "remove " {
		t.Fatalf("steps: %s", got)
	}
	v := flatten(m.View())
	if !strings.Contains(v, "Nothing was removed: the stack is as it was.") || strings.Contains(v, "currently DOWN") {
		t.Fatalf("a failed first step must not claim the stack is down:\n%s", v)
	}
}

func TestKeptImagesAreReportedInTheResultNotTreatedAsFailure(t *testing.T) {
	m, _, _, fw := wipeHarness(t, true)
	fw.info.Elsewhere = map[string][]string{"sha256:redis": {"other-redis-1"}}
	m = fullWipe(t, m)
	card, ok := m.modal.(*infoModal)
	if !ok || card.title != "Fresh start finished" {
		t.Fatalf("a kept image is not a failure: %T %+v", m.modal, m.modal)
	}
	if !strings.Contains(flatten(m.View()), "Kept: valkey:8-alpine (in use by other-redis-1)") {
		t.Fatalf("kept image missing from the result:\n%s", m.View())
	}
	for _, c := range m.log {
		if strings.Contains(c.Command, "image rm valkey:8-alpine") {
			t.Fatalf("a shared image was removed: %s", c.Command)
		}
	}
}

func TestOtherActionsAreBlockedWhileAWipeRuns(t *testing.T) {
	m, fa, _, _ := wipeHarness(t, true)
	fa.block = make(chan struct{})
	m = openWizard(t, m)
	m = tick(t, m, optStart)
	m = run(t, m, key("enter"))
	nm, cmd := m.Update(key("y"))
	m = nm.(Model)
	nm, _ = m.Update(cmd().(tea.Msg))
	m = nm.(Model)
	if !m.wipeRun.active {
		t.Fatal("setup: wipe should be running")
	}
	before := len(fa.called())
	for _, k := range []string{"W", "f", "F", "d", "D", "r", "s"} {
		nm, c := m.Update(key(k))
		m = nm.(Model)
		if c != nil {
			t.Errorf("%s started a command during a wipe", k)
		}
		// r/p/s have no meaning in the images view; the others say a run is in progress.
		if m.notice.text == "" {
			t.Errorf("%s: expected an explanation", k)
		}
		if k != "r" && k != "s" && !strings.Contains(m.notice.text, "running") {
			t.Errorf("%s: expected a busy message, got %q", k, m.notice.text)
		}
		m.notice = notice{}
	}
	if len(fa.called()) != before {
		t.Fatalf("a command ran during the wipe: %v", fa.called()[before:])
	}
	close(fa.block)
}

func TestWipeStepResultWithoutARunIsDropped(t *testing.T) {
	m, _, _, _ := wipeHarness(t, true)
	nm, cmd := m.Update(wipeStepMsg{idx: 2, res: runner.Result{Args: []string{"docker", "x"}}})
	if cmd != nil || len(nm.(Model).log) != 0 {
		t.Fatalf("a stray result must be ignored")
	}
}

func TestWipeUsesTheStackFilesCapturedAtOpen(t *testing.T) {
	m, fa, _, _ := wipeHarness(t, true)
	m = fullWipe(t, m)
	// After `down` the stack disappears from the list; later steps must still
	// carry the files that were captured when the wizard opened.
	for _, e := range m.log {
		if strings.Contains(e.Command, "docker compose") {
			if !strings.Contains(e.Command, "-f /w/api/compose.yml") || !strings.Contains(e.Command, "--project-directory /w/api") {
				t.Fatalf("a compose command lost the stack's files: %s", e.Command)
			}
		}
	}
	sawUp := false
	for _, e := range m.log {
		sawUp = sawUp || strings.HasSuffix(e.Command, " up -d")
	}
	if !sawUp {
		t.Fatalf("the start step must have run with the captured files: %v", wipeSteps(fa))
	}
}

// On a short terminal the command list shrinks, but the destructive warning and
// the typed-name prompt must always remain on screen.
func TestTypedPromptSurvivesShortTerminals(t *testing.T) {
	for _, h := range []int{24, 20, 18, 16} {
		m, _, _, _ := wipeHarness(t, true)
		m = run(t, m, tea.WindowSizeMsg{Width: 100, Height: h})
		m = openWizard(t, m)
		m = tick(t, m, optImages)
		m = tick(t, m, optVolumes)
		m = tick(t, m, optCache)
		m = run(t, m, key("enter"))
		m = typeText(t, m, "vyl")

		v := flatten(m.View())
		for _, want := range []string{`Type "vylor-chat-api" to confirm`, "> vyl_", "cannot be undone"} {
			if !strings.Contains(v, want) {
				t.Errorf("height %d: %q was pushed off screen:\n%s", h, want, m.View())
			}
		}
		if lines := strings.Count(m.View(), "\n") + 1; lines > h {
			t.Errorf("height %d: %d lines overflow", h, lines)
		}
	}
}

func TestPlanNotesSurviveShortTerminals(t *testing.T) {
	for _, h := range []int{24, 18, 16} {
		m, _, _, _ := freshHarness(t)
		m = run(t, m, tea.WindowSizeMsg{Width: 100, Height: h})
		m = run(t, m, key("F"))
		v := flatten(m.View())
		for _, want := range []string{"Volumes are kept", "briefly interrupted"} {
			if !strings.Contains(v, want) {
				t.Errorf("height %d: %q pushed off screen:\n%s", h, want, m.View())
			}
		}
	}
}

func TestFitRowsNeverDropsHeadOrTail(t *testing.T) {
	head, tail := []string{"H1", "H2"}, []string{"T1", "T2", "T3"}
	flex := []string{"f1", "f2", "f3", "f4", "f5", "f6"}
	for room := 12; room >= 1; room-- {
		out := fitRows(head, flex, tail, room)
		if len(out) > max(room, len(tail)) {
			t.Errorf("room %d: %d rows", room, len(out))
		}
		if room >= len(head)+len(tail)+1 {
			j := strings.Join(out, "|")
			if !strings.Contains(j, "H1") || !strings.Contains(j, "T3") {
				t.Errorf("room %d lost head or tail: %v", room, out)
			}
		}
		if len(out) == 0 || out[len(out)-1] != "T3" {
			t.Errorf("room %d: the last tail row (the prompt) must stay last: %v", room, out)
		}
	}
}

func TestWizardCanPageThroughEveryCommand(t *testing.T) {
	m, _, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)
	m = run(t, m, tea.WindowSizeMsg{Width: 80, Height: 16})
	_ = m.View() // the renderer records the hidden count for the key handler
	if wiz(m).hidden <= 0 {
		t.Fatal("a long plan should say how many commands are hidden")
	}
	for range 20 {
		m = run(t, m, key("pgdown"))
	}
	if wiz(m).window.first <= 0 || !strings.Contains(flatten(m.View()), "above") {
		t.Fatalf("the plan did not scroll to the last commands:\n%s", m.View())
	}
}

func TestWizardRefusesConfirmationOnDryRunFailure(t *testing.T) {
	m, _, _, _ := wipeHarness(t, true)
	m = openWizard(t, m)
	wiz(m).info.PreviewErr = "compose could not read the files"
	m = run(t, m, key("enter"))
	if w, ok := m.modal.(*wizard); !ok || w.confirming {
		t.Fatalf("a failed dry run must not open confirmation: %T", m.modal)
	}
	if !strings.Contains(flatten(m.View()), "Cannot review the plan: compose could not read the files") {
		t.Fatalf("the refusal is not explained:\n%s", m.View())
	}
	wiz(m).info.PreviewErr = ""
	m = run(t, m, key("enter"))
	if w, ok := m.modal.(*wizard); !ok || !w.confirming {
		t.Fatalf("normal dry runs still open confirmation: %T", m.modal)
	}
}

func TestWizardUnknownVolumeListKeepsOptionUsable(t *testing.T) {
	m, _, _, fw := wipeHarness(t, true)
	fw.info.Sizes.VolumeListKnown = false
	fw.info.Sizes.Volumes = compose.Size{}
	m = openWizard(t, m)
	v := flatten(m.View())
	if !strings.Contains(v, "Volumes - unknown") {
		t.Fatalf("unknown volume list not shown:\n%s", v)
	}
	m = tick(t, m, optVolumes)
	if !wiz(m).wipe.Volumes {
		t.Fatal("an unknown volume list must not disable the option")
	}
}

func TestWipeResultListsSharedNetworksAsKept(t *testing.T) {
	m, _, _, _ := wipeHarness(t, true)
	m = fullWipe(t, m)
	v := flatten(m.View())
	for _, want := range []string{"Kept: Network shared", "still in use by something outside this stack"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "Failed:") {
		t.Fatal("a kept shared network is not a failure")
	}
}
