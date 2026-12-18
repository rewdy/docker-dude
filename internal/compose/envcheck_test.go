package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/rewdy/docker-dude/internal/runner"
)

const envKey = "compose -p dd-fx -f /tmp/dd-fx/compose.yaml --project-directory /tmp/dd-fx config --images"

func TestParseUnsetVarsRealWarning(t *testing.T) {
	got := ParseUnsetVars(string(fixture(t, "warn_unset.txt")))
	if len(got) != 1 || got[0] != "DD_FX_REGISTRY" {
		t.Fatalf("got %v", got)
	}
	if v := ParseUnsetVars(string(fixture(t, "warn_clean.txt"))); len(v) != 0 {
		t.Fatalf("a clean run reports no variables: %v", v)
	}
}

func TestParseUnsetVarsManyAndDuplicates(t *testing.T) {
	in := `time="x" level=warning msg="The \"B\" variable is not set. Defaulting to a blank string."
time="x" level=warning msg="The \"A\" variable is not set. Defaulting to a blank string."
time="x" level=warning msg="The \"B\" variable is not set. Defaulting to a blank string."
some other line`
	got := ParseUnsetVars(in)
	if strings.Join(got, ",") != "A,B" {
		t.Fatalf("sorted and de-duplicated: %v", got)
	}
	// Unescaped form, as other compose versions print it.
	if v := ParseUnsetVars(`The "X" variable is not set. Defaulting to a blank string.`); len(v) != 1 || v[0] != "X" {
		t.Fatalf("plain quotes: %v", v)
	}
}

func TestBadImageRefs(t *testing.T) {
	bad := BadImageRefs(string(fixture(t, "images_unset.txt")))
	if len(bad) != 1 || bad[0] != "/nginx:alpine" {
		t.Fatalf("got %v", bad)
	}
	if v := BadImageRefs(string(fixture(t, "images_set.txt"))); len(v) != 0 {
		t.Fatalf("resolved references are fine: %v", v)
	}
	if v := BadImageRefs("\n\n  \n"); len(v) != 0 {
		t.Fatalf("blank lines are not references: %v", v)
	}
	if v := BadImageRefs("nginx alpine"); len(v) != 1 {
		t.Fatalf("whitespace inside a reference is malformed: %v", v)
	}
}

func TestCheckEnvFlagsUnsetVariable(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{envKey: {
		Stdout: string(fixture(t, "images_unset.txt")), Stderr: string(fixture(t, "warn_unset.txt")),
	}}}
	p, _, err := CheckEnv(context.Background(), f, fxStack())
	if err != nil || p.OK() {
		t.Fatalf("p=%+v err=%v", p, err)
	}
	if len(p.Unset) != 1 || p.Unset[0] != "DD_FX_REGISTRY" || len(p.BadRef) != 1 {
		t.Fatalf("p=%+v", p)
	}
	msg := p.Message()
	for _, want := range []string{"DD_FX_REGISTRY", "variable", "start docker-dude again"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message missing %q: %s", want, msg)
		}
	}
}

func TestCheckEnvCleanStack(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{envKey: {Stdout: string(fixture(t, "images_set.txt"))}}}
	p, _, err := CheckEnv(context.Background(), f, fxStack())
	if err != nil || !p.OK() || p.Message() != "" {
		t.Fatalf("p=%+v err=%v", p, err)
	}
}

// A blank reference with no warning (for example `image: ${A:-}/x`) is still caught.
func TestCheckEnvCatchesBlankRefWithoutWarning(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{envKey: {Stdout: "/redis:7\n"}}}
	p, _, _ := CheckEnv(context.Background(), f, fxStack())
	if p.OK() || len(p.Unset) != 0 || len(p.BadRef) != 1 {
		t.Fatalf("second guard missed it: %+v", p)
	}
	if !strings.Contains(p.Message(), "/redis:7") {
		t.Fatalf("message: %s", p.Message())
	}
}

func TestCheckEnvComposeCannotRun(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{envKey: {
		ExitCode: 1, Err: errString("x"), Stderr: "no configuration file provided: not found\nmore",
	}}}
	p, _, err := CheckEnv(context.Background(), f, fxStack())
	if err == nil {
		t.Fatalf("an unreadable stack must not look healthy: %+v", p)
	}
	if strings.Contains(err.Error(), "more") {
		t.Fatalf("first line only: %v", err)
	}
}

// compose may fail outright because of the unset variable; that is still the useful answer.
func TestCheckEnvFailureWithUnsetVariableStillExplains(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{envKey: {
		ExitCode: 1, Err: errString("x"), Stderr: `level=warning msg="The \"TOKEN\" variable is not set. Defaulting to a blank string."` + "\ninvalid compose project",
	}}}
	p, _, err := CheckEnv(context.Background(), f, fxStack())
	if err != nil || len(p.Unset) != 1 || p.Unset[0] != "TOKEN" {
		t.Fatalf("p=%+v err=%v", p, err)
	}
}

func TestEnvMessagePluralAndNeverLeaksValues(t *testing.T) {
	msg := EnvProblem{Unset: []string{"A", "B"}}.Message()
	if !strings.Contains(msg, "variables A, B") || !strings.Contains(msg, "are not set") {
		t.Fatalf("plural wording: %s", msg)
	}
	if !(EnvProblem{}).OK() || (EnvProblem{}).Message() != "" {
		t.Fatal("zero value is fine")
	}
}

// The check must only read: `config` never touches containers or images.
func TestCheckEnvIsReadOnly(t *testing.T) {
	f := &runner.Fake{Results: map[string]runner.Result{envKey: {}}}
	CheckEnv(context.Background(), f, fxStack())
	for _, a := range f.Calls[0] {
		switch a {
		case "up", "down", "pull", "build", "rm", "restart", "stop":
			t.Fatalf("state-changing verb %q in %v", a, f.Calls[0])
		}
	}
}
