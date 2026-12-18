package compose

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/rewdy/docker-dude/internal/runner"
)

func wipeStack() Stack {
	return Stack{Name: "p", ConfigFiles: []string{"/w/c.yml"}, ProjectDir: "/w"}
}

func wipeImages() []ServiceImage {
	return []ServiceImage{
		{Service: "api", Ref: "p-api", ImageID: "sha256:api", Built: true, State: "running"},
		{Service: "cache", Ref: "valkey:8", ImageID: "sha256:valkey", State: "running"},
		{Service: "web", Ref: "nginx:alpine", ImageID: "sha256:nginx", State: "paused"},
	}
}

func verbs(p Plan) []string {
	var out []string
	for _, s := range p.Steps {
		out = append(out, s.Kind.String()+":"+s.Service)
	}
	return out
}

func TestFreshStartContainersOnly(t *testing.T) {
	p, kept := FreshStart(wipeStack(), wipeImages(), Wipe{}, nil)
	if len(p.Steps) != 1 || p.Steps[0].Kind != StepDown || len(kept) != 0 {
		t.Fatalf("steps %v kept %v", verbs(p), kept)
	}
	if !reflect.DeepEqual(p.Steps[0].Args, append(append([]string{}, base...), "down")) {
		t.Fatalf("argv: %v", p.Steps[0].Args)
	}
	for _, a := range p.Steps[0].Args {
		if a == "-v" || a == "--rmi" {
			t.Fatalf("a containers-only wipe must not delete data or images: %v", p.Steps[0].Args)
		}
	}
}

func TestFreshStartEverythingInTheDocumentedOrder(t *testing.T) {
	p, _ := FreshStart(wipeStack(), wipeImages(), Wipe{Images: true, Volumes: true, BuildCache: true, Start: true}, nil)
	want := []string{
		"remove:",          // down -v
		"remove image:api", // images, alphabetical by service
		"remove image:cache",
		"remove image:web",
		"clear build cache:", // cache
		"build:api",          // fetch fresh: builds and pulls first ...
		"pull:cache",
		"pull:web",
		"recreate:", // ... then a single up -d
	}
	// pulls come before builds in MakeFresh; assert the phases, not the exact interleave.
	got := verbs(p)
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	phase := func(v string) int {
		switch {
		case v == "remove:":
			return 0
		case strings.HasPrefix(v, "remove image"):
			return 1
		case strings.HasPrefix(v, "clear"):
			return 2
		case strings.HasPrefix(v, "pull") || strings.HasPrefix(v, "build"):
			return 3
		}
		return 4
	}
	last := -1
	for _, v := range got {
		if ph := phase(v); ph < last {
			t.Fatalf("out of order at %s: %v", v, got)
		} else {
			last = ph
		}
	}
	if got[0] != "remove:" || got[len(got)-1] != "recreate:" {
		t.Fatalf("down first, up last: %v", got)
	}
}

func TestFreshStartArgv(t *testing.T) {
	p, _ := FreshStart(wipeStack(), wipeImages(), Wipe{Images: true, Volumes: true, BuildCache: true, Start: true}, nil)
	cmds := p.Commands()
	has := func(want string) {
		t.Helper()
		for _, c := range cmds {
			if c == want {
				return
			}
		}
		t.Errorf("missing %q in\n%s", want, strings.Join(cmds, "\n"))
	}
	pre := "docker compose -p p -f /w/c.yml --project-directory /w "
	has(pre + "down -v")
	has("docker image rm nginx:alpine")
	has("docker builder prune -f")
	has(pre + "build --pull api")
	has(pre + "pull cache")
	has(pre + "up -d")
	for _, c := range cmds {
		if strings.Contains(c, "--rmi") {
			t.Errorf("--rmi would untag images other projects use: %s", c)
		}
		if strings.Contains(c, "--no-deps") {
			t.Errorf("a whole-stack start must not use --no-deps: %s", c)
		}
	}
}

func TestFreshStartVolumesFlagOnlyWhenTicked(t *testing.T) {
	for _, vol := range []bool{false, true} {
		p, _ := FreshStart(wipeStack(), wipeImages(), Wipe{Volumes: vol}, nil)
		has := false
		for _, a := range p.Steps[0].Args {
			has = has || a == "-v"
		}
		if has != vol {
			t.Errorf("Volumes=%v but -v=%v", vol, has)
		}
	}
}

func TestFreshStartWithoutStartNeverFetchesOrStarts(t *testing.T) {
	p, _ := FreshStart(wipeStack(), wipeImages(), Wipe{Images: true, BuildCache: true}, nil)
	for _, s := range p.Steps {
		switch s.Kind {
		case StepPull, StepBuild, StepUp:
			t.Fatalf("a stack that stays down must not be fetched or started: %v", verbs(p))
		}
	}
}

func TestFreshStartKeepsImagesUsedElsewhere(t *testing.T) {
	imgs := wipeImages()
	elsewhere := map[string][]string{"sha256:nginx": {"other-web-1"}, "sha256:valkey": {"a", "b"}}
	p, kept := FreshStart(wipeStack(), imgs, Wipe{Images: true}, elsewhere)

	removed := map[string]bool{}
	for _, s := range p.Steps {
		if s.Kind == StepRmImage {
			removed[s.Service] = true
		}
	}
	if !removed["api"] || removed["web"] || removed["cache"] {
		t.Fatalf("only unshared images are removed: %v", removed)
	}
	if len(kept) != 2 {
		t.Fatalf("kept: %+v", kept)
	}
	got := map[string]string{}
	for _, k := range kept {
		got[k.Ref] = k.Reason
	}
	if got["nginx:alpine"] != "in use by other-web-1" || got["valkey:8"] != "in use by a, b" {
		t.Fatalf("reasons: %v", got)
	}
}

func TestFreshStartRemovesASharedImageOnceAndSkipsMissingOnes(t *testing.T) {
	imgs := []ServiceImage{
		{Service: "a", Ref: "app:1", ImageID: "sha256:same"},
		{Service: "b", Ref: "app:1", ImageID: "sha256:same"}, // two services, one image
		{Service: "gone", Ref: "x:1"},                        // not on disk
		{Service: "blank", Ref: "/y:1", ImageID: "sha256:y"}, // malformed reference
	}
	p, _ := FreshStart(wipeStack(), imgs, Wipe{Images: true}, nil)
	n := 0
	for _, s := range p.Steps {
		if s.Kind == StepRmImage {
			n++
			if s.Args[2] != "app:1" {
				t.Errorf("unexpected image removal: %v", s.Args)
			}
		}
	}
	if n != 1 {
		t.Fatalf("expected exactly one removal, got %d: %v", n, verbs(p))
	}
}

func TestFreshStartStartedStackIsCreatedNotRecreated(t *testing.T) {
	// With containers removed, every service needs creating, including ones that
	// were stopped before: the wizard promises the stack comes back.
	imgs := wipeImages()
	imgs = append(imgs, ServiceImage{Service: "job", Ref: "busybox:1", ImageID: "sha256:bb", State: "exited"})
	p, _ := FreshStart(wipeStack(), imgs, Wipe{Start: true}, nil)
	var pulls []string
	for _, s := range p.Steps {
		if s.Kind == StepPull {
			pulls = append(pulls, s.Service)
		}
	}
	if len(pulls) != 3 { // cache, job, web (api is built)
		t.Fatalf("pulls: %v", pulls)
	}
	ups := 0
	for _, s := range p.Steps {
		if s.Kind == StepUp {
			ups++
		}
	}
	if ups != 1 {
		t.Fatalf("exactly one up -d expected, got %d", ups)
	}
}

func TestWipeDestructive(t *testing.T) {
	if (Wipe{Start: true}).Destructive() {
		t.Fatal("starting is not destructive")
	}
	for _, w := range []Wipe{{Images: true}, {Volumes: true}, {BuildCache: true}} {
		if !w.Destructive() {
			t.Errorf("%+v should be destructive", w)
		}
	}
}

func TestUsedElsewhereIgnoresThisProjectAndFlagsOthers(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{
		"ps -a --filter ancestor=sha256:api --format {{.Names}}|{{.Label \"com.docker.compose.project\"}}":    {Stdout: "p-api-1|p\n"},
		"ps -a --filter ancestor=sha256:valkey --format {{.Names}}|{{.Label \"com.docker.compose.project\"}}": {Stdout: "p-cache-1|p\nother-redis|other\nstandalone|\n"},
		"ps -a --filter ancestor=sha256:nginx --format {{.Names}}|{{.Label \"com.docker.compose.project\"}}":  {Stdout: ""},
	}}
	got := UsedElsewhere(context.Background(), f, "p", wipeImages())

	if len(got["sha256:api"]) != 0 || len(got["sha256:nginx"]) != 0 {
		t.Fatalf("this stack's own containers do not make an image shared: %v", got)
	}
	if !reflect.DeepEqual(got["sha256:valkey"], []string{"other-redis", "standalone"}) {
		t.Fatalf("other projects' and unlabelled containers share it: %v", got["sha256:valkey"])
	}
}

func TestUsedElsewhereTreatsAFailedCheckAsShared(t *testing.T) {
	f := &runner.Fake{} // every call fails
	got := UsedElsewhere(context.Background(), f, "p", wipeImages()[:1])
	if len(got["sha256:api"]) == 0 {
		t.Fatal("if sharing cannot be determined the image must be kept, not deleted")
	}
	p, kept := FreshStart(wipeStack(), wipeImages()[:1], Wipe{Images: true}, got)
	for _, s := range p.Steps {
		if s.Kind == StepRmImage {
			t.Fatal("an image that could not be checked was scheduled for removal")
		}
	}
	if len(kept) != 1 || !strings.Contains(kept[0].Reason, "could not check") {
		t.Fatalf("kept: %+v", kept)
	}
}

func TestUsedElsewhereAsksOncePerImageID(t *testing.T) {
	f := &runner.Fake{}
	imgs := []ServiceImage{
		{Service: "a", Ref: "x:1", ImageID: "sha256:same"},
		{Service: "b", Ref: "x:1", ImageID: "sha256:same"},
		{Service: "c"},
	}
	UsedElsewhere(context.Background(), f, "p", imgs)
	if len(f.Calls) != 1 {
		t.Fatalf("calls: %v", f.Calls)
	}
}
