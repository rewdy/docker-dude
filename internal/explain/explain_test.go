package explain

import (
	"strings"
	"testing"
)

func TestEveryKeyHasAnExplainer(t *testing.T) {
	var all []string
	all = append(all, ActionKeys...)
	all = append(all, StateKeys...)
	all = append(all, PaneKeys...)
	all = append(all, StatusKeys...)
	all = append(all, WizardKeys...)
	all = append(all, VolumeKeys...)
	all = append(all, EnvUnset, HealthUnhealthy, HealthStarting, ContainerRun)

	for _, k := range all {
		e, ok := For(k)
		if !ok {
			t.Errorf("no explainer for %s", k)
			continue
		}
		if strings.TrimSpace(e.Title) == "" || len(e.Body) < 20 {
			t.Errorf("%s: explainer too thin: %+v", k, e)
		}
	}
}

func TestNoOrphanEntries(t *testing.T) {
	known := map[string]bool{}
	for _, k := range append(append(ActionKeys, StateKeys...), PaneKeys...) {
		known[k] = true
	}
	for _, k := range StatusKeys {
		known[k] = true
	}
	for _, k := range WizardKeys {
		known[k] = true
	}
	for _, k := range VolumeKeys {
		known[k] = true
	}
	for _, k := range []string{EnvUnset, HealthUnhealthy, HealthStarting, ContainerRun} {
		known[k] = true
	}
	for k := range entries {
		if !known[k] {
			t.Errorf("entry %q is not listed in a key set, so the coverage test cannot see it", k)
		}
	}
}

func TestForStateCoversDockerStates(t *testing.T) {
	cases := map[string]string{
		"running": StateRunning, "paused": StatePaused, "exited": StateExited,
		"restarting": StateRestart, "created": StateCreated, "dead": StateDead,
		"": StateUnknown, "weird": StateUnknown,
	}
	for in, want := range cases {
		if got := ForState(in); got != want {
			t.Errorf("ForState(%q)=%s want %s", in, got, want)
		}
		if _, ok := For(ForState(in)); !ok {
			t.Errorf("ForState(%q) maps to a key with no entry", in)
		}
	}
}

// The spec requires the down explanation to say volumes are kept and the
// volume variant to say what it additionally deletes.
func TestDownExplainersStateVolumeBehaviour(t *testing.T) {
	down, _ := For(ActionDown)
	if !strings.Contains(strings.ToLower(down.Body), "volumes") || !strings.Contains(down.Body, "KEPT") {
		t.Errorf("down must say volumes are kept: %q", down.Body)
	}
	dv, _ := For(ActionDownVolume)
	if !strings.Contains(dv.Body, "DELETES") || !strings.Contains(dv.Body, "stack name") {
		t.Errorf("down -v must warn and mention typing the name: %q", dv.Body)
	}
}

func TestRestartExplainerMentionsNoRepull(t *testing.T) {
	e, _ := For(ActionRestart)
	if !strings.Contains(e.Body, "re-pull") {
		t.Errorf("restart explainer should set expectations about images: %q", e.Body)
	}
}

func TestFailureSummaries(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Cannot connect to the Docker daemon at unix:///x.sock", "isn't running"},
		{"no such service: nope", "isn't defined"},
		{"Error: No such container: abc", "no longer exists"},
		{"Bind for 0.0.0.0:80 failed: port is already allocated", "using that port"},
		{"listen tcp :80: bind: address already in use", "using that port"},
		{"service \"web\" is not running", "isn't running"},
		{"permission denied while trying to connect", "refused permission"},
		{"no configuration file provided: not found", "compose file"},
		{"OCI runtime exec failed: exec failed: unable to start container process: exec: \"zsh\": executable file not found", "doesn't exist inside"},
		{"something totally new", "exact output is below"},
		{"", "exact output is below"},
	}
	for _, c := range cases {
		if got := Failure(c.in); !strings.Contains(got, c.want) {
			t.Errorf("Failure(%q)=%q want substring %q", c.in, got, c.want)
		}
	}
}

func TestRenderFillsPlaceholdersAndNeverLeaksBraces(t *testing.T) {
	vars := map[string]string{"compose": "docker compose -p p -f /w/c.yml --project-directory /w", "service": "web", "reason": "registry unreachable", "vars": "DD_REG"}
	for k := range entries {
		e, ok := Render(k, vars)
		if !ok {
			t.Fatalf("%s: not found", k)
		}
		if strings.ContainsAny(e.Title+e.Body, "{}") {
			t.Errorf("%s: unfilled placeholder: %q", k, e.Body)
		}
	}
	// Missing values become "?", never a raw marker.
	e, _ := Render(StatusNewer, nil)
	if strings.Contains(e.Body, "{") || !strings.Contains(e.Body, "?") {
		t.Errorf("missing values must read as ?: %q", e.Body)
	}
	if _, ok := Render("nope", vars); ok {
		t.Error("unknown key")
	}
}

func TestEntriesUseOnlyDocumentedPlaceholders(t *testing.T) {
	ok := map[string]bool{}
	for _, p := range Placeholders {
		ok["{"+p+"}"] = true
	}
	for k, e := range entries {
		for _, m := range placeholderRE.FindAllString(e.Title+e.Body, -1) {
			if !ok[m] {
				t.Errorf("%s uses undocumented placeholder %s", k, m)
			}
		}
	}
}

// The spec requires specific content in each stale-reason explainer.
func TestStaleReasonExplainersSayWhatTheSpecRequires(t *testing.T) {
	vars := map[string]string{"compose": "docker compose -p p", "service": "web", "reason": "r", "vars": "V"}
	get := func(k string) string { e, _ := Render(k, vars); return e.Body }

	newer := get(StatusNewer)
	for _, w := range []string{"does not re-pull a tag that already exists locally", "docker compose -p p pull web", "up -d --no-deps web", "restart"} {
		if !strings.Contains(newer, w) {
			t.Errorf("newer: missing %q", w)
		}
	}
	built := get(StatusBuilt)
	for _, w := range []string{"cached layers", "build --pull web", "--no-cache"} {
		if !strings.Contains(built, w) {
			t.Errorf("built: missing %q", w)
		}
	}
	rec := get(StatusRecreate)
	if !strings.Contains(rec, "Restarting does not switch images") || !strings.Contains(rec, "up -d --no-deps web") {
		t.Errorf("recreate: %q", rec)
	}
	unk := get(StatusUnknown)
	if !strings.Contains(unk, "could not be checked") || !strings.Contains(unk, "age is the only indicator") {
		t.Errorf("unknown: %q", unk)
	}
	env := get(EnvUnset)
	if !strings.Contains(env, "V") || !strings.Contains(env, "turned off") {
		t.Errorf("env: %q", env)
	}
}

// The wizard cards must carry the warnings the spec requires.
func TestWizardExplainersWarnAboutScopeAndData(t *testing.T) {
	cache, _ := For(WizardCache)
	for _, w := range []string{"EVERY project", "shared", "slower"} {
		if !strings.Contains(cache.Body, w) {
			t.Errorf("build cache card missing %q: %s", w, cache.Body)
		}
	}
	vol, _ := For(WizardVolumes)
	if !strings.Contains(vol.Body, "cannot be undone") || !strings.Contains(vol.Body, "data") {
		t.Errorf("volumes card: %s", vol.Body)
	}
	img, _ := For(WizardImages)
	if !strings.Contains(img.Body, "another project") || !strings.Contains(img.Body, "kept") {
		t.Errorf("images card must say shared images are kept: %s", img.Body)
	}
	order, _ := For(WizardOrder)
	for _, w := range []string{"1.", "5.", "first failure", "left down"} {
		if !strings.Contains(order.Body, w) {
			t.Errorf("order card missing %q: %s", w, order.Body)
		}
	}
	if o, _ := For(WizardOverview); !strings.Contains(o.Body, "stack name") {
		t.Errorf("overview must mention the typed confirmation: %s", o.Body)
	}
}

// The cards the spec requires must say what it requires.
func TestVolumeExplainersSayWhatTheSpecRequires(t *testing.T) {
	get := func(k string) string { e, _ := For(k); return e.Body }
	if b := get(VolStackDown); !strings.Contains(b, "stack") || !strings.Contains(b, "begin empty") || !strings.Contains(b, "database") {
		t.Errorf("stack-down must warn it may be a stopped stack's database: %s", b)
	}
	if b := get(VolUnlabelled); !strings.Contains(b, "peek") && !strings.Contains(b, "Press p") {
		t.Errorf("unlabelled must point at peek: %s", b)
	}
	if b := get(VolUnlabelled); !strings.Contains(b, "cannot say who made it") {
		t.Errorf("unlabelled must say why Docker cannot tell: %s", b)
	}
	if b := get(VolInUse); !strings.Contains(b, "stopped") || !strings.Contains(b, "refuse") {
		t.Errorf("in use must say stopped containers count and Docker refuses: %s", b)
	}
	if b := get(VolPeek); !strings.Contains(b, "read-only") || !strings.Contains(b, "never downloads") || !strings.Contains(b, "no network") {
		t.Errorf("peek must state its safety properties: %s", b)
	}
	d := get(VolDelete)
	for _, w := range []string{"permanently", "no undo", "exact name", "number", "one at a time"} {
		if !strings.Contains(d, w) {
			t.Errorf("delete card missing %q: %s", w, d)
		}
	}
	if strings.Contains(strings.ToLower(d), "prune") {
		t.Errorf("the app never prunes; the card must not suggest it: %s", d)
	}
}
