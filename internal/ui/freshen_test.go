package ui

import (
	"errors"
	"github.com/charmbracelet/lipgloss"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/runner"
)

// freshHarness is an images view over a stack with one pulled service (redis,
// running), one built service (api, running) and one stopped service (job).
func freshHarness(t *testing.T) (Model, *fakeActions, *fakeImages, *fakeChecker) {
	t.Helper()
	m, fa, _ := withActions(t)
	run1 := func(svc, ref string, built bool, state string) compose.ServiceImage {
		si := svcImg(svc, ref, 70)
		si.Built, si.State, si.Container = built, state, "p-"+svc+"-1"
		if built {
			si.Digests = nil
		}
		return si
	}
	fi := &fakeImages{
		list: map[string][]compose.ServiceImage{
			"vylor-chat-api": {
				run1("api", "p-api", true, "running"),
				run1("job", "busybox:1", false, "exited"),
				run1("redis", "valkey:8-alpine", false, "running"),
			},
			"other-stack": {run1("db", "postgres:16", false, "running")},
		},
		env: map[string]compose.EnvProblem{},
	}
	fc := newFakeChecker(map[string]compose.UpstreamResult{
		"valkey:8-alpine": {State: compose.UpstreamNewer},
		"busybox:1":       {State: compose.UpstreamNewer},
		"postgres:16":     {State: compose.UpstreamCurrent},
	})
	m = m.WithImages(fi, fc)
	m = run(t, m, key("i"))
	return m, fa, fi, fc
}

func steps(fa *fakeActions) []string {
	var out []string
	for _, c := range fa.called() {
		if strings.HasPrefix(c, "step ") {
			out = append(out, strings.TrimPrefix(c, "step "))
		}
	}
	return out
}

// ---- 4.3 plan modal -------------------------------------------------------

func TestMakeFreshOpensPlanWithExactCommandsAndRunsNothing(t *testing.T) {
	m, fa, _, _ := freshHarness(t)
	m = selectImage(t, m, "redis")
	m = run(t, m, key("f"))

	if m.modal == nil {
		t.Fatalf("plan should be open; notice=%+v", m.notice)
	}
	if len(steps(fa)) != 0 {
		t.Fatalf("nothing may run before confirmation: %v", fa.called())
	}
	v := flatten(m.View())
	for _, want := range []string{
		"Make redis fresh?",
		"pull redis", "up -d --no-deps redis",
		"-p vylor-chat-api",
		"briefly interrupted", "Volumes are kept",
		"y run", "n/esc cancel",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("plan missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "no-cache") {
		t.Errorf("no-cache toggle must not be offered for a pull-only plan:\n%s", v)
	}
	golden(t, "plan_pull", m.View()+"\n")
}

func TestWholeStackPlanListsEveryServiceAndLeavesStoppedOneStopped(t *testing.T) {
	m, _, _, _ := freshHarness(t)
	m = run(t, m, key("F"))
	if m.modal == nil {
		t.Fatalf("notice=%+v", m.notice)
	}
	v := flatten(m.View())
	for _, want := range []string{
		"Make 3 services of vylor-chat-api fresh?",
		"build --pull api", "pull job", "pull redis",
		"Left out: job (not running: image fetched, container left stopped)",
		"t no-cache",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "up -d --no-deps job") {
		t.Errorf("a stopped service must not be started:\n%s", v)
	}
}

func TestNoCacheToggleChangesEveryBuildCommand(t *testing.T) {
	m, fa, _, _ := freshHarness(t)
	m = run(t, m, key("F"))
	m = run(t, m, key("t"))

	v := flatten(m.View())
	if !strings.Contains(v, "build --pull --no-cache api") || !strings.Contains(v, "every layer is rebuilt") {
		t.Fatalf("toggle on:\n%s", v)
	}
	if strings.Contains(v, "pull --no-cache") && !strings.Contains(v, "build --pull --no-cache") {
		t.Fatalf("no-cache only belongs on builds:\n%s", v)
	}
	m = run(t, m, key("t"))
	if strings.Contains(flatten(m.View()), "--no-cache") {
		t.Fatal("toggle off must remove it")
	}
	m = run(t, m, key("t"))
	m = run(t, m, key("y"))
	var built []string
	for _, s := range steps(fa) {
		if strings.HasPrefix(s, "build") {
			built = append(built, s)
		}
	}
	if len(built) != 1 {
		t.Fatalf("steps: %v", steps(fa))
	}
	// And the executed build really carried the flag.
	ran := false
	for _, e := range m.log {
		if strings.Contains(e.Command, "build --pull --no-cache api") {
			ran = true
		}
	}
	if !ran {
		t.Fatalf("the confirmed no-cache build did not run with the flag: %+v", m.log)
	}
}

func TestPlanCancelChangesNothing(t *testing.T) {
	for _, k := range []string{"n", "esc"} {
		m, fa, _, _ := freshHarness(t)
		m = selectImage(t, m, "redis")
		m = run(t, m, key("f"))
		m = run(t, m, key(k))
		if m.modal != nil || len(steps(fa)) != 0 || len(m.log) != 0 {
			t.Fatalf("%s: modal=%v steps=%v log=%v", k, m.modal != nil, steps(fa), m.log)
		}
	}
}

func TestPlanIgnoresStrayKeys(t *testing.T) {
	m, fa, _, _ := freshHarness(t)
	m = selectImage(t, m, "redis")
	m = run(t, m, key("f"))
	for _, k := range []string{"x", "enter", "r", "q", "tab", "d"} {
		m = run(t, m, key(k))
	}
	if m.modal == nil || len(steps(fa)) != 0 {
		t.Fatal("stray keys must neither confirm nor dismiss")
	}
}

func TestPlanFitsTheScreen(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {120, 40}, {60, 20}} {
		m, _, _, _ := freshHarness(t)
		m = run(t, m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		m = run(t, m, key("F"))
		if lines := strings.Count(m.View(), "\n") + 1; lines > sz[1] {
			t.Errorf("%dx%d: %d lines overflow", sz[0], sz[1], lines)
		}
	}
}

// ---- 4.4 refusals ---------------------------------------------------------

func TestUnsetVariableRefusesAndRunsNoStateChangingCommand(t *testing.T) {
	m, fa, fi, _ := freshHarness(t)
	fi.env["vylor-chat-api"] = compose.EnvProblem{Unset: []string{"GITLAB_DEPENDENCY_PROXY"}}
	m = selectImage(t, m, "redis")
	m = run(t, m, key("f"))

	if m.modal != nil {
		t.Fatal("no plan may open with an unset variable")
	}
	if !m.notice.isErr || !strings.Contains(m.notice.text, "GITLAB_DEPENDENCY_PROXY") || !strings.Contains(m.notice.text, "Nothing was changed") {
		t.Fatalf("notice: %+v", m.notice)
	}
	if len(fa.called()) != 0 {
		t.Fatalf("no command may run: %v", fa.called())
	}
}

func TestEnvCheckRunsFreshEveryTimeNotFromAStaleBanner(t *testing.T) {
	m, fa, fi, _ := freshHarness(t)
	m = selectImage(t, m, "redis")
	// The banner is healthy, but the variable disappears before the user presses f.
	fi.env["vylor-chat-api"] = compose.EnvProblem{BadRef: []string{"/redis:8"}}
	m = run(t, m, key("f"))
	if m.modal != nil || !strings.Contains(m.notice.text, "/redis:8") {
		t.Fatalf("a stale healthy banner must not authorise the action: modal=%v notice=%+v", m.modal != nil, m.notice)
	}
	if len(fa.called()) != 0 {
		t.Fatalf("calls: %v", fa.called())
	}
}

func TestUnreadableComposeFilesRefuse(t *testing.T) {
	m, fa, fi, _ := freshHarness(t)
	fi.err = errors.New("compose config failed: no configuration file provided")
	m = selectImage(t, m, "redis")
	// The list was loaded before the failure; fail only the pre-flight read.
	fi.envErr = errors.New("could not read the compose files: moved")
	m = run(t, m, key("f"))
	if m.modal != nil || !m.notice.isErr || !strings.Contains(m.notice.text, "Nothing was changed") {
		t.Fatalf("modal=%v notice=%+v", m.modal != nil, m.notice)
	}
	if len(fa.called()) != 0 {
		t.Fatalf("calls: %v", fa.called())
	}
}

func TestOneOffContainerIsRefusedWithTheExistingExplanation(t *testing.T) {
	m, fa, _ := withActions(t)
	fi := &fakeImages{list: map[string][]compose.ServiceImage{}, env: map[string]compose.EnvProblem{}}
	m = m.WithImages(fi, newFakeChecker(nil))
	m = run(t, m, key("tab"))
	for range 3 {
		m = run(t, m, key("down"))
	}
	m = run(t, m, key("f"))
	if !strings.Contains(m.notice.text, "one-off") || m.modal != nil {
		t.Fatalf("modal=%v notice=%+v", m.modal != nil, m.notice)
	}
	if len(fa.called()) != 0 || fi.nEnv != 0 {
		t.Fatalf("nothing may run or even be checked: calls=%v env=%d", fa.called(), fi.nEnv)
	}
}

func TestNothingToRefreshSaysWhy(t *testing.T) {
	m, _, fi, _ := freshHarness(t)
	fi.list["vylor-chat-api"] = []compose.ServiceImage{{Service: "blank", Ref: "/nginx:alpine", State: "running"}}
	m = run(t, m, key("F"))
	if m.modal != nil || !strings.Contains(m.notice.text, "Nothing to refresh") || !strings.Contains(m.notice.text, "blank") {
		t.Fatalf("modal=%v notice=%+v", m.modal != nil, m.notice)
	}
}

func TestMakeFreshWithoutImagesSourceIsUnavailable(t *testing.T) {
	m, _, _ := withActions(t)
	m = run(t, m, key("f"))
	if !strings.Contains(m.notice.text, "unavailable") || m.modal != nil {
		t.Fatalf("notice=%+v", m.notice)
	}
}

func TestMakeFreshNeedsASelectedStack(t *testing.T) {
	be := newBackend()
	be.stacks = nil
	m, _ := boot(t, be)
	m = m.WithActions(&fakeActions{}).WithImages(&fakeImages{}, newFakeChecker(nil))
	m = run(t, m, key("F"))
	if !strings.Contains(m.notice.text, "Select a stack") {
		t.Fatalf("notice=%+v", m.notice)
	}
}

// ---- 4.5 progress, log, refresh, failure ----------------------------------

func TestRunShowsStepProgressAndStaysResponsive(t *testing.T) {
	m, fa, _, _ := freshHarness(t)
	fa.block = make(chan struct{})
	m = selectImage(t, m, "redis")
	m = run(t, m, key("f"))

	nm, cmd := m.Update(key("y"))
	m = nm.(Model)
	nm, cmd = m.Update(cmd().(tea.Msg)) // startPlanMsg -> first step command
	m = nm.(Model)
	if cmd == nil || !m.running.active {
		t.Fatalf("plan not started: %+v", m.running)
	}
	if v := m.View(); !strings.Contains(v, "working: step 1/2: pulling redis") {
		t.Fatalf("progress not shown:\n%s", v)
	}

	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	nm, _ = m.Update(key("tab"))
	if nm.(Model).focus == m.focus {
		t.Fatal("input must still be handled while a pull runs")
	}
	_ = nm.(Model).View()

	close(fa.block)
	msg := <-done
	nm, cmd = m.Update(msg)
	m = nm.(Model)
	if !strings.Contains(m.View(), "step 2/2: recreating redis") {
		t.Fatalf("second step not named:\n%s", m.View())
	}
	_ = cmd
}

func TestRunLogsEveryCommandAndRefreshesAfterwards(t *testing.T) {
	m, fa, fi, fc := freshHarness(t)
	m = selectImage(t, m, "redis")
	before := fi.nImg

	m = run(t, m, key("f"))
	m = run(t, m, key("y"))

	if got := strings.Join(steps(fa), "|"); got != "pull redis|recreate redis" {
		t.Fatalf("steps: %s", got)
	}
	if len(m.log) != 2 {
		t.Fatalf("log: %+v", m.log)
	}
	for i, want := range []string{"pull redis", "up -d --no-deps redis"} {
		if !strings.Contains(m.log[i].Command, want) || !m.log[i].OK {
			t.Errorf("log %d: %+v", i, m.log[i])
		}
	}
	if m.running.active || m.busy != 0 {
		t.Fatalf("run state leaked: %+v busy=%d", m.running, m.busy)
	}
	if !m.notice.good || !strings.Contains(m.notice.text, "Made fresh: redis") {
		t.Fatalf("notice: %+v", m.notice)
	}
	if fi.nImg <= before {
		t.Fatal("images must be re-read after the run")
	}
	if len(fc.forgotten) != 1 || fc.forgotten[0] != "valkey:8-alpine" {
		t.Fatalf("only the refreshed image's registry answer is discarded: %v", fc.forgotten)
	}
}

func TestRowReadsCurrentAfterRefresh(t *testing.T) {
	m, _, fi, fc := freshHarness(t)
	m = selectImage(t, m, "redis")
	if r, _ := rowFor(m, "redis"); r.status().String() != "newer available" {
		t.Fatalf("setup: %v", r.status())
	}
	m = run(t, m, key("f"))
	// After the pull the registry copy is what is on disk.
	fc.answers["valkey:8-alpine"] = compose.UpstreamResult{State: compose.UpstreamCurrent}
	m = run(t, m, key("y"))
	_ = fi
	if r, _ := rowFor(m, "redis"); r.status().String() != "current" {
		t.Fatalf("after a successful refresh the row must read current, got %v", r.status())
	}
}

func TestFailedPullStopsExplainsAndLeavesContainerAlone(t *testing.T) {
	m, fa, _, _ := freshHarness(t)
	fa.stepResults = map[string]runner.Result{
		"pull redis": {ExitCode: 1, Err: errors.New("x"), Stderr: "pull access denied\nsecond line", Duration: 80 * time.Millisecond},
	}
	m = selectImage(t, m, "redis")
	m = run(t, m, key("f"))
	m = run(t, m, key("y"))

	if got := strings.Join(steps(fa), "|"); got != "pull redis" {
		t.Fatalf("a recreate ran after a failed pull: %s", got)
	}
	if !m.notice.isErr {
		t.Fatalf("notice: %+v", m.notice)
	}
	for _, want := range []string{`Stopped at "pulling redis"`, "1 step(s) not run", "container untouched"} {
		if !strings.Contains(m.notice.text, want) {
			t.Errorf("notice missing %q: %s", want, m.notice.text)
		}
	}
	if len(m.log) != 1 || m.log[0].OK || !strings.HasPrefix(m.log[0].Err, "pull access denied") {
		t.Fatalf("failed command must be logged with its output: %+v", m.log)
	}
	if v := m.View(); !strings.Contains(v, "FAILED") || !strings.Contains(v, "! pull access denied") {
		t.Fatalf("raw output must be visible:\n%s", v)
	}
	if m.running.active || m.busy != 0 {
		t.Fatalf("state leaked: %+v busy=%d", m.running, m.busy)
	}
}

func TestFailedBuildHasTheSameShape(t *testing.T) {
	m, fa, _, _ := freshHarness(t)
	fa.stepResults = map[string]runner.Result{
		"build api": {ExitCode: 1, Err: errors.New("x"), Stderr: "failed to solve"},
	}
	m = selectImage(t, m, "api")
	m = run(t, m, key("f"))
	m = run(t, m, key("y"))
	if got := strings.Join(steps(fa), "|"); got != "build api" {
		t.Fatalf("steps: %s", got)
	}
	if !strings.Contains(m.notice.text, `Stopped at "building api"`) || !strings.Contains(m.notice.text, "container untouched") {
		t.Fatalf("notice: %s", m.notice.text)
	}
}

func TestFailureDuringRecreateDoesNotClaimTheContainerWasUntouched(t *testing.T) {
	m, fa, _, _ := freshHarness(t)
	fa.stepResults = map[string]runner.Result{
		"recreate redis": {ExitCode: 1, Err: errors.New("x"), Stderr: "port is already allocated"},
	}
	m = selectImage(t, m, "redis")
	m = run(t, m, key("f"))
	m = run(t, m, key("y"))
	if strings.Contains(m.notice.text, "untouched") {
		t.Fatalf("a failed recreate may have stopped the old container: %s", m.notice.text)
	}
	if !strings.Contains(m.notice.text, "already using that port") {
		t.Fatalf("plain-English summary expected: %s", m.notice.text)
	}
}

func TestOtherActionsAreBlockedWhileAPlanRuns(t *testing.T) {
	m, fa, _, _ := freshHarness(t)
	fa.block = make(chan struct{})
	m = selectImage(t, m, "redis")
	m = run(t, m, key("f"))
	nm, cmd := m.Update(key("y"))
	m = nm.(Model)
	nm, _ = m.Update(cmd().(tea.Msg))
	m = nm.(Model)
	if !m.running.active {
		t.Fatal("setup: plan should be running")
	}

	for _, k := range []string{"f", "F", "d", "D"} {
		nm, c := m.Update(key(k))
		m = nm.(Model)
		if c != nil && k != "f" && k != "F" {
			t.Errorf("%s: started a command during a run", k)
		}
		if !strings.Contains(m.notice.text, "refresh is running") {
			t.Errorf("%s: expected the busy message, got %q", k, m.notice.text)
		}
		m.notice = notice{}
	}
	close(fa.block)
	for _, c := range fa.called() {
		if strings.HasPrefix(c, "preview") || strings.HasPrefix(c, "down") {
			t.Fatalf("a destructive action started during a run: %v", fa.called())
		}
	}
}

func TestStaleStepResultIsIgnored(t *testing.T) {
	m, _, _, _ := freshHarness(t)
	nm, cmd := m.Update(stepDoneMsg{idx: 3, res: runner.Result{Args: []string{"docker", "x"}}})
	m = nm.(Model)
	if cmd != nil || len(m.log) != 0 {
		t.Fatalf("a result with no run in flight must be dropped: log=%v", m.log)
	}
}

func TestSuccessTextNamesStoppedServices(t *testing.T) {
	p := compose.MakeFresh(compose.Stack{Name: "p"}, []compose.ServiceImage{
		{Service: "a", Ref: "a:1", State: "running"},
		{Service: "b", Ref: "b:1", State: "exited"},
	}, nil, false)
	got := successText(p)
	if got != "Made fresh: a, b. Left stopped: b." {
		t.Fatalf("got %q", got)
	}
}

// The status line is one row. On an 80-column terminal the part the user needs
// (where it stopped and whether the container was touched) must be visible.
func TestFailureNoticeKeyFactsFitAnEightyColumnLine(t *testing.T) {
	m, fa, _, _ := freshHarness(t)
	fa.stepResults = map[string]runner.Result{
		"pull redis": {ExitCode: 1, Err: errors.New("x"), Stderr: "pull access denied"},
	}
	m = run(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = selectImage(t, m, "redis")
	m = run(t, m, key("f"))
	m = run(t, m, key("y"))

	status := stripANSI(m.statusLine())
	for _, want := range []string{`Stopped at "pulling redis"`, "container untouched"} {
		if !strings.Contains(status, want) {
			t.Errorf("80-column status line lost %q: %q", want, status)
		}
	}
	// Recreate failures must still not claim the container is untouched.
	fa.stepResults = map[string]runner.Result{"recreate redis": {ExitCode: 1, Err: errors.New("x"), Stderr: "boom"}}
	m2, _, _, _ := freshHarness(t)
	m2 = m2.WithActions(fa)
	m2 = run(t, m2, tea.WindowSizeMsg{Width: 80, Height: 24})
	m2 = selectImage(t, m2, "redis")
	m2 = run(t, m2, key("f"))
	m2 = run(t, m2, key("y"))
	if strings.Contains(stripANSI(m2.statusLine()), "untouched") {
		t.Errorf("recreate failure claimed the container was untouched: %q", m2.statusLine())
	}
}

// The status line is one row and is cut at the screen edge. The outcome ("nothing
// was changed") has to be the first thing in a refusal, not something that
// disappears at the right edge after a long explanation.
func TestRefusalLeadsWithTheOutcomeAndSurvivesEightyColumns(t *testing.T) {
	long := "GITLAB_DEPENDENCY_PROXY"
	for _, tc := range []struct {
		name, key, outcome string
	}{{"make fresh", "F", "Nothing was changed."}, {"wizard", "W", "Nothing was removed."}} {
		m, _, fi, _ := freshHarness(t)
		m = m.WithWipe(&fakeWipe{info: wipeInfo(true)})
		fi.env["vylor-chat-api"] = compose.EnvProblem{Unset: []string{long}}
		m = run(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
		m = run(t, m, key(tc.key))

		status := stripANSI(m.statusLine())
		if !strings.HasPrefix(status, tc.outcome) {
			t.Errorf("%s: the outcome must come first: %q", tc.name, status)
		}
		if !strings.Contains(status, long[:12]) {
			t.Errorf("%s: the variable name must be visible at 80 columns: %q", tc.name, status)
		}
		if lipgloss.Width(status) > 80 {
			t.Errorf("%s: status is %d wide", tc.name, lipgloss.Width(status))
		}
	}
}
