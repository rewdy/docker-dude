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
	all = append(all, HealthUnhealthy, HealthStarting, ContainerRun)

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
	for _, k := range []string{HealthUnhealthy, HealthStarting, ContainerRun} {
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
