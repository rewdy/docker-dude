package compose

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rewdy/docker-dude/internal/runner"
)

func fxStack() Stack {
	return Stack{Name: "dd-fx", ConfigFiles: []string{"/tmp/dd-fx/compose.yaml"}, ProjectDir: "/tmp/dd-fx"}
}

const (
	cfgKey     = "compose -p dd-fx -f /tmp/dd-fx/compose.yaml --project-directory /tmp/dd-fx config --format json"
	inspectKey = "image inspect busybox:1.36 dd-fx-api nginx:alpine"
)

func fxFake(t *testing.T) *runner.Fake {
	return &runner.Fake{Results: map[string]runner.Result{
		cfgKey:     {Stdout: string(fixture(t, "config_fx.json"))},
		inspectKey: {Stdout: string(fixture(t, "inspect_fx.json"))},
	}}
}

func fxContainers(t *testing.T) []Container {
	cs, err := ParseContainers(fixture(t, "ps_fx.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

func byService(list []ServiceImage) map[string]ServiceImage {
	m := map[string]ServiceImage{}
	for _, s := range list {
		m[s.Service] = s
	}
	return m
}

func TestListImagesRealFixtures(t *testing.T) {
	got, err := ListImages(context.Background(), fxFake(t), fxStack(), fxContainers(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d services", len(got))
	}
	by := byService(got)

	web := by["web"]
	if web.Ref != "nginx:alpine" || web.Built || !web.Local() {
		t.Fatalf("web: %+v", web)
	}
	if len(web.Digests) != 1 || !strings.HasPrefix(web.Digests[0], "sha256:") {
		t.Fatalf("web digests: %v", web.Digests)
	}
	if web.Platform.String() != "linux/arm64/v8" || web.Size != 62661000 {
		t.Fatalf("web platform/size: %v %d", web.Platform, web.Size)
	}
	if web.Created.Year() != 2026 {
		t.Fatalf("created not parsed: %v", web.Created)
	}

	old := by["old"]
	if old.Ref != "busybox:1.36" || old.Created.Year() != 2023 {
		t.Fatalf("old: %+v", old)
	}

	api := by["api"]
	if !api.Built || api.Ref != "dd-fx-api" {
		t.Fatalf("api should be built: %+v", api)
	}
	if len(api.Digests) != 0 {
		t.Fatalf("a locally built image has no repo digest: %v", api.Digests)
	}
	if !api.Local() {
		t.Fatal("bare reference must match its implicit :latest tag")
	}
}

func TestListImagesIsSortedAndAttachesContainers(t *testing.T) {
	got, _ := ListImages(context.Background(), fxFake(t), fxStack(), fxContainers(t))
	var names []string
	for _, s := range got {
		names = append(names, s.Service)
	}
	if strings.Join(names, ",") != "api,old,web" {
		t.Fatalf("order: %v", names)
	}
	web := byService(got)["web"]
	if web.Container != "dd-fx-web-1" || web.State != "running" || web.ContainerID != web.ImageID {
		t.Fatalf("container not attached: %+v", web)
	}
}

func TestRecreateNeeded(t *testing.T) {
	cases := []struct {
		name string
		si   ServiceImage
		want bool
	}{
		{"same image", ServiceImage{ContainerID: "sha256:a", ImageID: "sha256:a"}, false},
		{"image moved on", ServiceImage{ContainerID: "sha256:old", ImageID: "sha256:new"}, true},
		{"no container", ServiceImage{ImageID: "sha256:new"}, false},
		{"image not on disk", ServiceImage{ContainerID: "sha256:old"}, false},
		{"neither", ServiceImage{}, false},
	}
	for _, c := range cases {
		if got := c.si.RecreateNeeded(); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestListImagesDetectsPulledNotRecreated(t *testing.T) {
	cs := fxContainers(t)
	for i := range cs {
		if cs[i].Service == "web" {
			cs[i].ImageID = "sha256:" + strings.Repeat("0", 64) // container predates the current image
		}
	}
	got, _ := ListImages(context.Background(), fxFake(t), fxStack(), cs)
	by := byService(got)
	if !by["web"].RecreateNeeded() {
		t.Fatal("web should need a recreate")
	}
	if by["old"].RecreateNeeded() || by["api"].RecreateNeeded() {
		t.Fatal("untouched services must not be flagged")
	}
}

func TestListImagesIgnoresOneOffContainers(t *testing.T) {
	cs := append(fxContainers(t), Container{Service: "web", Name: "dd-fx-web-run-1", OneOff: true, State: "running", ImageID: "sha256:zzz"})
	got, _ := ListImages(context.Background(), fxFake(t), fxStack(), cs)
	if web := byService(got)["web"]; web.Container != "dd-fx-web-1" || web.RecreateNeeded() {
		t.Fatalf("one-off must not shadow the real container: %+v", web)
	}
}

func TestListImagesWithImageMissingFromDisk(t *testing.T) {
	f := fxFake(t)
	// docker prints what it found and exits 1 for the rest.
	f.Results[inspectKey] = runner.Result{
		Stdout: string(fixture(t, "inspect_partial.json")), ExitCode: 1,
		Stderr: string(fixture(t, "inspect_partial.err")), Err: errString("exit status 1"),
	}
	got, err := ListImages(context.Background(), f, fxStack(), fxContainers(t))
	if err != nil {
		t.Fatalf("a missing image is not an error: %v", err)
	}
	by := byService(got)
	if !by["web"].Local() {
		t.Fatal("the image that exists must still be reported")
	}
	if by["old"].Local() || by["api"].Local() {
		t.Fatal("images that are not on disk must say so")
	}
	if by["old"].Ref != "busybox:1.36" {
		t.Fatalf("reference kept so it can be pulled: %+v", by["old"])
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestListImagesConfigFailure(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{
		cfgKey: {ExitCode: 1, Err: errString("x"), Stderr: "no configuration file provided: not found\nmore"},
	}}
	_, err := ListImages(context.Background(), f, fxStack(), nil)
	if err == nil || !strings.Contains(err.Error(), "no configuration file provided") || strings.Contains(err.Error(), "more") {
		t.Fatalf("got %v", err)
	}
}

func TestListImagesInspectFailureThatIsNotMissing(t *testing.T) {
	f := fxFake(t)
	f.Results[inspectKey] = runner.Result{ExitCode: 1, Err: errString("x"), Stderr: "Cannot connect to the Docker daemon"}
	if _, err := ListImages(context.Background(), f, fxStack(), nil); err == nil {
		t.Fatal("daemon failure must surface")
	}
}

func TestNormalizeRef(t *testing.T) {
	cases := map[string]string{
		"nginx":                         "nginx:latest",
		"nginx:alpine":                  "nginx:alpine",
		"reg.io:443/ns/app":             "reg.io:443/ns/app:latest", // a port is not a tag
		"reg.io:443/ns/app:1":           "reg.io:443/ns/app:1",
		"app@sha256:abc":                "app@sha256:abc",
		"":                              "",
		"dd-fx-api":                     "dd-fx-api:latest",
		"gitlab.example.com:5050/a/b/c": "gitlab.example.com:5050/a/b/c:latest",
	}
	for in, want := range cases {
		if got := normalizeRef(in); got != want {
			t.Errorf("normalizeRef(%q)=%q want %q", in, got, want)
		}
	}
}

func TestParseConfigImagesDefaultsBuiltName(t *testing.T) {
	cfg := `{"name":"proj","services":{"app":{"build":{"context":"."}},"db":{"image":"postgres:16"}}}`
	refs, built, err := ParseConfigImages([]byte(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if refs["app"] != "proj-app" || !built["app"] {
		t.Fatalf("built service without image: %q built=%v", refs["app"], built["app"])
	}
	if refs["db"] != "postgres:16" || built["db"] {
		t.Fatalf("db: %q built=%v", refs["db"], built["db"])
	}
	if _, _, err := ParseConfigImages([]byte("junk")); err == nil {
		t.Fatal("junk must error")
	}
}

func TestParseInspectEmptyAndInvalid(t *testing.T) {
	if m, err := ParseInspect(nil); err != nil || len(m) != 0 {
		t.Fatalf("empty: %v %v", m, err)
	}
	if _, err := ParseInspect([]byte("{")); err == nil {
		t.Fatal("invalid json must error")
	}
}

func TestPlatformString(t *testing.T) {
	if got := (Platform{"linux", "arm64", ""}).String(); got != "linux/arm64" {
		t.Fatal(got)
	}
	if got := (Platform{"linux", "arm64", "v8"}).String(); got != "linux/arm64/v8" {
		t.Fatal(got)
	}
}

var _ = time.Now

func TestListImagesDoesNotInspectBlankReferences(t *testing.T) {
	cfg := `{"name":"p","services":{"web":{"image":"/nginx:alpine"},"db":{"image":"postgres:16"}}}`
	f := &runner.Fake{Results: map[string]runner.Result{
		cfgKey:                      {Stdout: cfg},
		"image inspect postgres:16": {Stdout: "[]"},
	}}
	got, err := ListImages(context.Background(), f, fxStack(), nil)
	if err != nil {
		t.Fatalf("blank references must not break the listing: %v", err)
	}
	for _, c := range f.Calls {
		if strings.Join(c, " ") == "image inspect /nginx:alpine postgres:16" || strings.Contains(strings.Join(c, " "), "/nginx") {
			t.Fatalf("blank reference was passed to docker: %v", c)
		}
	}
	if w := byService(got)["web"]; w.Local() || w.Ref != "/nginx:alpine" {
		t.Fatalf("web should be listed, not on disk: %+v", w)
	}
}

func TestValidRef(t *testing.T) {
	for ref, want := range map[string]bool{"nginx": true, "reg.io:443/a/b:1": true, "": false, "/nginx:alpine": false, "a b": false, "a\tb": false} {
		if ValidRef(ref) != want {
			t.Errorf("ValidRef(%q) != %v", ref, want)
		}
	}
}

func TestEnvShortNamesTheVariableAndWhatIsDisabled(t *testing.T) {
	one := EnvProblem{Unset: []string{"REG"}}.Short()
	for _, w := range []string{"REG", "is not set", "pulls, builds and recreates are disabled", "started with it set"} {
		if !strings.Contains(one, w) {
			t.Errorf("missing %q: %s", w, one)
		}
	}
	two := EnvProblem{Unset: []string{"A", "B"}}.Short()
	if !strings.Contains(two, "Variables A, B are not set") || !strings.Contains(two, "with them set") {
		t.Errorf("plural: %s", two)
	}
	if got := (EnvProblem{BadRef: []string{"/x:1"}}).Short(); !strings.Contains(got, "/x:1") || !strings.Contains(got, "disabled") {
		t.Errorf("blank-ref form: %s", got)
	}
	if (EnvProblem{}).Short() != "" {
		t.Error("healthy stack has no banner")
	}
}
