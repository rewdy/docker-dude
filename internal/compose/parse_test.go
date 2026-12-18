package compose

import (
	"context"
	"os"
	"testing"

	"github.com/rewdy/docker-dude/internal/runner"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseStacksReal(t *testing.T) {
	ss, err := ParseStacks(fixture(t, "ls_real.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 1 {
		t.Fatalf("got %d stacks", len(ss))
	}
	s := ss[0]
	if s.Name != "vylor-chat-api" || s.Running != 3 {
		t.Fatalf("got %+v", s)
	}
	if len(s.ConfigFiles) != 2 || s.ConfigFiles[1] != "/w/vylor-chat-api/docker-compose.local.yml" {
		t.Fatalf("config files: %v", s.ConfigFiles)
	}
}

func TestParseStacksEmpty(t *testing.T) {
	for _, in := range []string{"", "  \n", "[]"} {
		ss, err := ParseStacks([]byte(in))
		if err != nil || len(ss) != 0 {
			t.Fatalf("input %q: ss=%v err=%v", in, ss, err)
		}
	}
}

func TestParseStacksInvalid(t *testing.T) {
	if _, err := ParseStacks([]byte("{nope")); err == nil {
		t.Fatal("expected error")
	}
}

func TestRunningCount(t *testing.T) {
	cases := map[string]int{
		"running(4)":            4,
		"running(2), exited(1)": 2,
		"exited(1), running(3)": 3,
		"exited(2)":             0,
		"":                      0,
		"paused(1)":             0,
		"running(x)":            0,
	}
	for in, want := range cases {
		if got := runningCount(in); got != want {
			t.Errorf("runningCount(%q)=%d want %d", in, got, want)
		}
	}
}

func TestParseContainersReal(t *testing.T) {
	cs, err := ParseContainers(fixture(t, "ps_real.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 3 {
		t.Fatalf("got %d containers", len(cs))
	}
	by := map[string]Container{}
	for _, c := range cs {
		by[c.Service] = c
	}
	redis := by["redis"]
	if redis.ID != "795ceedc3457" || redis.State != "running" || redis.Health != "healthy" {
		t.Fatalf("redis: %+v", redis)
	}
	if redis.Ports != "0.0.0.0:6380->6379/tcp, [::]:6380->6379/tcp" {
		t.Fatalf("ports: %q", redis.Ports)
	}
	if redis.OneOff {
		t.Fatal("redis is not a one-off")
	}
}

func TestParseRunContainerIsOneOff(t *testing.T) {
	cs, err := ParseContainers(fixture(t, "ps_run_container.ndjson"))
	if err != nil || len(cs) != 1 {
		t.Fatalf("cs=%v err=%v", cs, err)
	}
	if !cs[0].OneOff {
		t.Fatalf("expected one-off: %+v", cs[0])
	}
	if cs[0].Service != "commercial-chat-api" {
		t.Fatalf("service: %q", cs[0].Service)
	}
}

func TestParseContainersArrayAndEmpty(t *testing.T) {
	cs, err := ParseContainers([]byte(`[{"Service":"a","State":"exited"}]`))
	if err != nil || len(cs) != 1 || cs[0].State != "exited" {
		t.Fatalf("cs=%v err=%v", cs, err)
	}
	cs, err = ParseContainers(nil)
	if err != nil || len(cs) != 0 {
		t.Fatalf("empty: cs=%v err=%v", cs, err)
	}
}

func TestParseBuiltServices(t *testing.T) {
	built := ParseBuiltServices(fixture(t, "config_built.json"))
	if !built["commercial-chat-api"] {
		t.Fatal("commercial-chat-api should be built")
	}
	for _, s := range []string{"nginx", "redis", "swagger-ui"} {
		if built[s] {
			t.Fatalf("%s should be pulled", s)
		}
	}
	if ParseBuiltServices([]byte("junk")) != nil {
		t.Fatal("junk should yield nil")
	}
}

func TestListContainersMarksBuilt(t *testing.T) {
	stack := Stack{Name: "p", ConfigFiles: []string{"/w/a.yml", "/w/b.yml"}}
	ps := string(fixture(t, "ps_run_container.ndjson"))
	f := &runner.Fake{Results: map[string]runner.Result{
		"compose -p p ps -a --format json":                          {Stdout: ps},
		"compose -p p -f /w/a.yml -f /w/b.yml config --format json": {Stdout: string(fixture(t, "config_built.json"))},
	}}
	cs, _, err := ListContainers(context.Background(), f, stack)
	if err != nil || len(cs) != 1 {
		t.Fatalf("cs=%v err=%v", cs, err)
	}
	if !cs[0].Built {
		t.Fatal("expected Built=true")
	}
}

func TestListContainersConfigUnreadable(t *testing.T) {
	stack := Stack{Name: "p", ConfigFiles: []string{"/gone.yml"}}
	f := &runner.Fake{Results: map[string]runner.Result{
		"compose -p p ps -a --format json": {Stdout: string(fixture(t, "ps_run_container.ndjson"))},
	}}
	cs, _, err := ListContainers(context.Background(), f, stack)
	if err != nil || len(cs) != 1 || cs[0].Built {
		t.Fatalf("should degrade to Built=false: cs=%v err=%v", cs, err)
	}
}

func TestListStacksFailure(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{
		"compose ls -a --format json": {ExitCode: 1, Stderr: "daemon down"},
	}}
	if _, _, err := ListStacks(context.Background(), f); err == nil {
		t.Fatal("expected error")
	}
}
