package ui

import (
	"docker-dude/internal/compose"
	"os"
	"strings"
	"testing"
)

// Every key the hint bar advertises must be in the README keymap, so the docs
// cannot drift from what the app tells the user.
func TestReadmeKeymapCoversAdvertisedKeys(t *testing.T) {
	b, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	readme := string(b)

	m, _, _ := withImages(t)
	states := []Model{m, run(t, m, key("tab")), run(t, m, key("i"))}
	for _, st := range states {
		for _, h := range st.hints() {
			k := h.key
			switch k {
			case "↑↓": // documented as up/down, j/k
				k = "`up`/`down`"
			case "D":
				k = "`D`"
			default:
				k = "`" + k + "`"
			}
			if !strings.Contains(readme, k) {
				t.Errorf("hint %q (%s) is not documented in the README keymap", h.key, h.label)
			}
		}
	}
}

// The README status table must list every status the engine can show.
func TestReadmeListsEveryImageStatus(t *testing.T) {
	b, _ := os.ReadFile("../../README.md")
	for _, want := range []string{"`current`", "`newer available`", "`pulled, not recreated`", "`built locally`", "`unknown`", "`not on disk`"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("README missing status %s", want)
		}
	}
}

// The README's make-fresh command table must match what the plan builder emits.
func TestReadmeMakeFreshCommandsMatchThePlan(t *testing.T) {
	b, _ := os.ReadFile("../../README.md")
	readme := string(b)
	s := compose.Stack{Name: "STACK", ConfigFiles: []string{"FILE"}, ProjectDir: "DIR"}
	imgs := []compose.ServiceImage{
		{Service: "SERVICE", Ref: "x:1", State: "running"},
		{Service: "BUILT", Ref: "y", Built: true, State: "running"},
	}
	plan := compose.MakeFresh(s, imgs, nil, false)
	seen := map[string]bool{}
	for _, st := range plan.Steps {
		verb := strings.Join(st.Args[len(s.Base()):], " ")
		verb = strings.NewReplacer("BUILT", "SERVICE").Replace(verb)
		seen[verb] = true
	}
	for _, want := range []string{"pull SERVICE", "build --pull SERVICE", "up -d --no-deps SERVICE"} {
		if !seen[want] {
			t.Errorf("plan no longer emits %q; update the README table", want)
		}
		if !strings.Contains(readme, "`"+"docker compose ... "+want+"`") {
			t.Errorf("README does not document %q", want)
		}
	}
	if !strings.Contains(readme, "--no-cache") || !strings.Contains(readme, "--no-deps") {
		t.Error("README must explain --no-cache and --no-deps")
	}
}
