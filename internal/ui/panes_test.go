package ui

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/theme"
)

var update = flag.Bool("update", false, "rewrite golden files")

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func plain(t *testing.T) {
	t.Helper()
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.Ascii)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing golden %s (run with -update): %v", path, err)
	}
	if string(want) != got {
		t.Fatalf("%s mismatch\n--- want ---\n%s\n--- got ---\n%s", name, want, got)
	}
}

func sampleStacks() []compose.Stack {
	return []compose.Stack{
		{Name: "vylor-chat-api", Running: 4, ConfigFiles: []string{"/w/api/compose.yml"}},
		{Name: "other-stack", Running: 2, ConfigFiles: []string{"/w/other/compose.yml"}},
		{Name: "stopped-one", Running: 0, ConfigFiles: []string{"/w/stopped/compose.yml"}},
	}
}

func sampleContainers() []compose.Container {
	return []compose.Container{
		{Service: "redis", Name: "p-redis-1", ID: "795ceedc3457", Image: "reg.io:443/ns/valkey/valkey:8-alpine", State: "running", Health: "healthy", Ports: "0.0.0.0:6380->6379/tcp, [::]:6380->6379/tcp"},
		{Service: "nginx", Name: "p-nginx-1", ID: "c12038bed57f", Image: "nginx:alpine", State: "running", Ports: "0.0.0.0:80->80/tcp, [::]:80->80/tcp"},
		{Service: "swagger-ui", Name: "p-swagger-1", ID: "2d9b0c1ceea1", Image: "swaggerapi/swagger-ui", State: "paused", Ports: "80/tcp, 8080/tcp"},
		{Service: "api", Name: "p-api-run-1", ID: "b96861903022", Image: "api", State: "running", Built: true, OneOff: true, Ports: "0.0.0.0:8898->5000/tcp"},
	}
}

func TestStacksPaneNavigation(t *testing.T) {
	p := &stacksPane{}
	p.setStacks(sampleStacks())
	if p.selectedName() != "vylor-chat-api" {
		t.Fatalf("first stack should be selected, got %q", p.selectedName())
	}
	p.move(1)
	if p.selectedName() != "other-stack" {
		t.Fatalf("got %q", p.selectedName())
	}
	p.move(10)
	if p.selectedName() != "stopped-one" {
		t.Fatalf("should clamp to last, got %q", p.selectedName())
	}
	p.move(-10)
	if p.selectedName() != "vylor-chat-api" {
		t.Fatalf("should clamp to first, got %q", p.selectedName())
	}
}

func TestStacksPaneKeepsSelectionAcrossRefresh(t *testing.T) {
	p := &stacksPane{}
	p.setStacks(sampleStacks())
	p.move(1) // other-stack
	// A new stack sorts ahead; selection must follow the name, not the index.
	p.setStacks(append([]compose.Stack{{Name: "aaa", Running: 1}}, sampleStacks()...))
	if p.selectedName() != "other-stack" {
		t.Fatalf("selection jumped to %q", p.selectedName())
	}
	// Selected stack disappears: clamp, don't panic.
	p.setStacks([]compose.Stack{{Name: "only", Running: 1}})
	if p.selectedName() != "only" {
		t.Fatalf("got %q", p.selectedName())
	}
	p.setStacks(nil)
	if _, ok := p.selected(); ok {
		t.Fatal("no selection expected for empty list")
	}
	p.move(1) // must not panic on empty
}

func TestStacksPaneEmptyState(t *testing.T) {
	plain(t)
	p := &stacksPane{}
	got := p.view(30, 4, theme.Unicode, true)
	golden(t, "stacks_empty", got+"\n")
	if !strings.Contains(got, "no stacks running") {
		t.Fatal("empty state message missing")
	}
}

func TestStacksPaneGolden(t *testing.T) {
	plain(t)
	p := &stacksPane{}
	p.setStacks(sampleStacks())
	golden(t, "stacks_list", p.view(30, 5, theme.Unicode, true)+"\n")
}

func TestStacksPaneScrollsToKeepSelectionVisible(t *testing.T) {
	plain(t)
	var many []compose.Stack
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		many = append(many, compose.Stack{Name: n, Running: 1})
	}
	p := &stacksPane{}
	p.setStacks(many)
	p.move(5)
	out := p.view(20, 3, theme.Unicode, true)
	if !strings.Contains(out, "> f") {
		t.Fatalf("selected row scrolled out of view:\n%s", out)
	}
	if got := len(strings.Split(out, "\n")); got != 3 {
		t.Fatalf("height %d, want 3", got)
	}
}

func TestLayoutDropsIDFirst(t *testing.T) {
	cases := []struct {
		width int
		want  []string
	}{
		// Minimum widths: 5 cols need 57, 4 need 43, 3 need 31, 2 need 22.
		{120, []string{"SERVICE", "IMAGE", "STATE", "PORTS", "ID"}},
		{57, []string{"SERVICE", "IMAGE", "STATE", "PORTS", "ID"}},
		{56, []string{"SERVICE", "IMAGE", "STATE", "PORTS"}},
		{42, []string{"SERVICE", "IMAGE", "STATE"}},
		{30, []string{"SERVICE", "IMAGE"}},
		{5, []string{"SERVICE"}},
	}
	for _, c := range cases {
		cols, widths := layout(c.width, nil)
		var got []string
		total := 0
		for i, col := range cols {
			got = append(got, col.title)
			total += widths[i]
		}
		total += 2 * (len(cols) - 1)
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("width %d: cols %v want %v", c.width, got, c.want)
		}
		if len(cols) > 1 && total > c.width {
			t.Errorf("width %d: layout needs %d", c.width, total)
		}
	}
}

func TestContainersTableGolden(t *testing.T) {
	plain(t)
	tb := &containersTable{}
	tb.setRows(sampleContainers())
	for _, w := range []int{100, 60, 36} {
		out := tb.view(w, 6, theme.Unicode, true)
		for i, l := range strings.Split(out, "\n") {
			if n := lipgloss.Width(l); n > w {
				t.Fatalf("width %d line %d is %d wide: %q", w, i, n, l)
			}
		}
		golden(t, "containers_"+strconv.Itoa(w), out+"\n")
	}
}

func TestContainersTableContent(t *testing.T) {
	plain(t)
	tb := &containersTable{}
	tb.setRows(sampleContainers())
	out := tb.view(120, 6, theme.Unicode, true)
	for _, want := range []string{
		"valkey:8-alpine", // registry and namespace stripped
		"6380>6379",       // ports compacted, v4/v6 deduped
		"api (built)",     // built marker
		"paused",          // state shown
		"[run]",           // one-off flagged
		"795ceedc3457",    // id on wide terminals
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Count(out, "6380>6379") != 1 {
		t.Errorf("ipv4/ipv6 duplicates not collapsed:\n%s", out)
	}
	narrow := tb.view(40, 6, theme.Unicode, true)
	if strings.Contains(narrow, "795ceedc3457") {
		t.Errorf("container id should be hidden on narrow terminals:\n%s", narrow)
	}
}

func TestContainersTableEmptyAndSelection(t *testing.T) {
	plain(t)
	tb := &containersTable{}
	if !strings.Contains(tb.view(40, 3, theme.ASCII, true), "no containers") {
		t.Fatal("empty message missing")
	}
	tb.setRows(sampleContainers())
	tb.move(2)
	if c, _ := tb.selected(); c.Service != "swagger-ui" {
		t.Fatalf("got %q", c.Service)
	}
	// Selection follows the container across refresh even if order changes.
	rows := sampleContainers()
	rows[0], rows[2] = rows[2], rows[0]
	tb.setRows(rows)
	if c, _ := tb.selected(); c.Service != "swagger-ui" {
		t.Fatalf("selection jumped to %q", c.Service)
	}
	tb.setRows(nil)
	if _, ok := tb.selected(); ok {
		t.Fatal("no selection for empty rows")
	}
}

func TestCompactPorts(t *testing.T) {
	cases := map[string]string{
		"":                                    "",
		"80/tcp, 8080/tcp":                    "80, 8080",
		"0.0.0.0:80->80/tcp, [::]:80->80/tcp": "80>80",
		"0.0.0.0:5678->5678/tcp, 0.0.0.0:8898->5000/tcp": "5678>5678, 8898>5000",
		"0.0.0.0:53->53/udp":                             "53>53/udp",
	}
	for in, want := range cases {
		if got := compactPorts(in); got != want {
			t.Errorf("compactPorts(%q)=%q want %q", in, got, want)
		}
	}
}

func TestShortImage(t *testing.T) {
	cases := map[string]string{
		"nginx:alpine": "nginx:alpine",
		"gitlab.research.vylor.com:443/granular/dependency_proxy/containers/nginx:alpine": "nginx:alpine",
		"swaggerapi/swagger-ui":           "swagger-ui",
		"app@sha256:0123456789abcdef0123": "app@sha256:01234567",
	}
	for in, want := range cases {
		if got := shortImage(in); got != want {
			t.Errorf("shortImage(%q)=%q want %q", in, got, want)
		}
	}
}

func TestWindow(t *testing.T) {
	cases := []struct{ n, sel, h, s, e int }{
		{3, 0, 5, 0, 3},
		{10, 0, 4, 0, 4},
		{10, 9, 4, 6, 10},
		{10, 5, 4, 3, 7},
		{5, 2, 0, 0, 0},
	}
	for _, c := range cases {
		s, e := window(c.n, c.sel, c.h)
		if s != c.s || e != c.e {
			t.Errorf("window(%d,%d,%d)=%d,%d want %d,%d", c.n, c.sel, c.h, s, e, c.s, c.e)
		}
	}
}
