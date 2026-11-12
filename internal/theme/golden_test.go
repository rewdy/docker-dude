package theme

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/muesli/termenv"
)

var update = flag.Bool("update", false, "rewrite golden files")

// golden compares got with testdata/<name>.golden, rewriting it under -update.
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

func TestBannerGolden(t *testing.T) {
	withProfile(t, termenv.Ascii) // no escapes: goldens are plain text
	cases := []struct {
		name  string
		width int
		g     Glyphs
	}{
		{"banner_wide_unicode", 100, Unicode},
		{"banner_wide_ascii", 100, ASCII},
		{"banner_exact", BannerWidth, Unicode},
		{"banner_narrow", 30, Unicode},
		{"banner_tiny", 8, ASCII},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			golden(t, c.name, Banner(c.width, c.g)+"\n")
		})
	}
}

func TestBannerCollapsesBelowMinimumWidth(t *testing.T) {
	withProfile(t, termenv.Ascii)
	got := Banner(BannerWidth-1, Unicode)
	if strings.Contains(got, "\n") {
		t.Fatalf("collapsed title must be one line:\n%s", got)
	}
	if !strings.HasPrefix(got, "docker dude") {
		t.Fatalf("got %q", got)
	}
}

func TestBannerWideIsFiveLinesAndFitsWidth(t *testing.T) {
	withProfile(t, termenv.Ascii)
	for _, w := range []int{BannerWidth, 60, 100, 200} {
		lines := strings.Split(Banner(w, Unicode), "\n")
		if len(lines) != BannerHeight {
			t.Fatalf("width %d: %d lines", w, len(lines))
		}
		for i, l := range lines {
			if n := len([]rune(l)); n > w {
				t.Fatalf("width %d line %d is %d wide: %q", w, i, n, l)
			}
		}
	}
}

func TestBannerKeepsGradientWhenColoured(t *testing.T) {
	withProfile(t, termenv.TrueColor)
	if got := Banner(100, Unicode); !strings.Contains(got, "\x1b[38;2;") {
		t.Fatal("expected truecolor escapes in banner")
	}
}

func TestBannerForCollapsesWhenTheTerminalIsShort(t *testing.T) {
	withProfile(t, termenv.Ascii)
	full := BannerFor(100, MinHeightForBanner, Unicode)
	if strings.Count(full, "\n")+1 != BannerHeight {
		t.Fatalf("at the minimum height the full banner is drawn:\n%s", full)
	}
	short := BannerFor(100, MinHeightForBanner-1, Unicode)
	if strings.Contains(short, "\n") || !strings.HasPrefix(short, "docker dude") {
		t.Fatalf("one row below the minimum the title collapses:\n%s", short)
	}
	if BannerFor(100, 0, Unicode) != Banner(100, Unicode) {
		t.Fatal("an unknown height (0) keeps the width-based behaviour")
	}
}
