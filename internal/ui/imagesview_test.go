package ui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/rewdy/docker-dude/internal/compose"
	"github.com/rewdy/docker-dude/internal/theme"
)

var imgNow = time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)

func sampleImageRows() []imageRow {
	mk := func(svc, ref string, ageDays int, size int64) compose.ServiceImage {
		return compose.ServiceImage{
			Service: svc, Ref: ref, ImageID: "sha256:" + svc, ContainerID: "sha256:" + svc,
			Created: imgNow.Add(-time.Duration(ageDays) * 24 * time.Hour), Size: size,
			Digests:  []string{"sha256:" + svc},
			Platform: compose.Platform{OS: "linux", Arch: "arm64", Variant: "v8"},
		}
	}
	redis := mk("redis", "reg.io:443/ns/valkey/valkey:8-alpine", 70, 48042294)
	nginx := mk("nginx", "nginx:alpine", 7, 62661000)
	swagger := mk("swagger-ui", "swaggerapi/swagger-ui", 70, 136583600)
	api := mk("api", "api", 1, 731792039)
	api.Built, api.Digests = true, nil
	stale := mk("worker", "worker:1", 3, 1500)
	stale.ContainerID = "sha256:older"
	gone := mk("batch", "batch:1", 0, 0)
	gone.ImageID, gone.Created = "", time.Time{}

	return []imageRow{
		{Image: api},
		{Image: gone},
		{Image: nginx, Upstream: compose.UpstreamResult{State: compose.UpstreamCurrent}, Checked: true},
		{Image: redis, Upstream: compose.UpstreamResult{State: compose.UpstreamNewer}, Checked: true},
		{Image: swagger, Upstream: compose.UpstreamResult{State: compose.UpstreamUnknown, Reason: compose.ReasonUnreachable}, Checked: true},
		{Image: stale, Upstream: compose.UpstreamResult{State: compose.UpstreamNewer}, Checked: true},
		{Image: mk("pending", "pending:1", 2, 9), Pending: true},
	}
}

func newImagesTable() *imagesTable {
	t := &imagesTable{now: func() time.Time { return imgNow }}
	t.setRows(sampleImageRows())
	return t
}

func TestImagesTableGolden(t *testing.T) {
	plain(t)
	tb := newImagesTable()
	for _, w := range []int{120, 80, 50} {
		out := tb.view(w, 10, theme.Unicode, true)
		for i, l := range strings.Split(out, "\n") {
			if n := lipgloss.Width(l); n > w {
				t.Fatalf("width %d line %d is %d wide: %q", w, i, n, l)
			}
		}
		golden(t, "images_"+strconv.Itoa(w), out+"\n")
	}
}

func TestImagesTableContent(t *testing.T) {
	plain(t)
	out := newImagesTable().view(120, 10, theme.Unicode, true)
	for _, want := range []string{
		"newer available", "current", "built locally", "pulled, not recreated", "not on disk",
		"checking...",
		"70d" /* redis age */, "7d", "1d",
		"valkey:8-alpine", "swagger-ui",
		"48MB", "731.8MB", "136.6MB",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// Unknown shows the unknown wording and still carries its age.
	var swaggerLine string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "swagger-ui") {
			swaggerLine = l
		}
	}
	if !strings.Contains(swaggerLine, "unknown") || !strings.Contains(swaggerLine, "70d") {
		t.Errorf("an unreachable registry still shows age: %q", swaggerLine)
	}
}

// Both the status and age must survive down to narrow widths: they are the point of the view.
func TestImagesTableKeepsStatusAndAgeWhenNarrow(t *testing.T) {
	plain(t)
	tb := newImagesTable()
	for _, w := range []int{120, 80, 60, 50, 40} {
		out := tb.view(w, 10, theme.Unicode, true)
		hdr := strings.Split(out, "\n")[0]
		for _, must := range []string{"SERVICE", "STATUS"} {
			if !strings.Contains(hdr, must) {
				t.Errorf("width %d lost %s: %q", w, must, hdr)
			}
		}
		if strings.Contains(out, "pulled, not recr…") || strings.Contains(out, "newer ava…") {
			t.Errorf("width %d truncated a status:\n%s", w, out)
		}
	}
	wide := strings.Split(tb.view(120, 10, theme.Unicode, true), "\n")[0]
	if !strings.Contains(wide, "SIZE") || !strings.Contains(wide, "IMAGE") {
		t.Errorf("wide layout shows everything: %q", wide)
	}
	narrow := strings.Split(tb.view(50, 10, theme.Unicode, true), "\n")[0]
	if strings.Contains(narrow, "SIZE") {
		t.Errorf("SIZE is dropped first: %q", narrow)
	}
}

func TestImagesTableColoursByMeaning(t *testing.T) {
	cases := []struct {
		svc   string
		color string
	}{
		{"nginx", theme.Green},
		{"redis", theme.Amber},
		{"worker", theme.Amber},
		{"batch", theme.Red},
		{"api", theme.Blue},
		{"swagger-ui", theme.Amber}, // unknown + 70 days: age caution
		{"pending", theme.Dim},
	}
	rows := map[string]imageRow{}
	for _, r := range sampleImageRows() {
		rows[r.Image.Service] = r
	}
	for _, c := range cases {
		if got := rows[c.svc].statusColor(imgNow); got != c.color {
			t.Errorf("%s: got %s want %s", c.svc, got, c.color)
		}
	}
}

func TestImagesTableSelectionFollowsServiceAcrossRefresh(t *testing.T) {
	tb := newImagesTable()
	tb.move(3)
	want := tb.rows[tb.sel].Image.Service
	rows := sampleImageRows()
	rows[0], rows[len(rows)-1] = rows[len(rows)-1], rows[0]
	tb.setRows(rows)
	if got := tb.rows[tb.sel].Image.Service; got != want {
		t.Fatalf("selection jumped from %s to %s", want, got)
	}
	tb.setRows(nil)
	if _, ok := tb.selected(); ok {
		t.Fatal("no selection for empty rows")
	}
	tb.move(1) // must not panic
}

func TestImagesTableEmptyState(t *testing.T) {
	plain(t)
	out := (&imagesTable{}).view(60, 4, theme.Unicode, true)
	if !strings.Contains(out, "no images to show") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestHumanSize(t *testing.T) {
	cases := map[int64]string{
		0: "-", -5: "-", 999: "999B", 1500: "1.5kB", 4105262: "4.1MB",
		48042294: "48MB", 731792039: "731.8MB", 3531000000: "3.5GB", 2000000000: "2GB",
	}
	for n, want := range cases {
		if got := humanSize(n); got != want {
			t.Errorf("humanSize(%d)=%q want %q", n, got, want)
		}
	}
}

func TestPendingRowSaysCheckingOnlyUntilAnswered(t *testing.T) {
	r := imageRow{Image: sampleImageRows()[6].Image, Pending: true}
	if r.statusText() != "checking..." {
		t.Fatalf("got %q", r.statusText())
	}
	r.Checked = true
	if r.statusText() != "unknown" {
		t.Fatalf("answered: got %q", r.statusText())
	}
	// A certain local fact is never hidden behind a spinner.
	stale := sampleImageRows()[5]
	stale.Pending, stale.Checked = true, false
	if stale.statusText() != "pulled, not recreated" {
		t.Fatalf("got %q", stale.statusText())
	}
}
