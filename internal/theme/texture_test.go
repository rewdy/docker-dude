package theme

import (
	"strings"
	"testing"

	"github.com/muesli/termenv"
)

func TestTextureGolden(t *testing.T) {
	withProfile(t, termenv.Ascii)
	for _, g := range []Glyphs{Unicode, ASCII} {
		t.Run(g.Name, func(t *testing.T) {
			var b strings.Builder
			b.WriteString("slant: " + g.SlantFill(12) + "\n")
			b.WriteString("dots:  " + g.DotFill(12) + "\n")
			b.WriteString("check: " + g.CheckFill(12) + "\n")
			b.WriteString("block: " + g.Block + "\n")
			golden(t, "texture_"+g.Name, b.String())
		})
	}
}

func TestFillEdgeCases(t *testing.T) {
	for _, g := range []Glyphs{Unicode, ASCII} {
		if g.SlantFill(0) != "" || g.SlantFill(-3) != "" {
			t.Errorf("%s: slant zero/negative should be empty", g.Name)
		}
		if g.DotFill(0) != "" || g.DotFill(-1) != "" {
			t.Errorf("%s: dots zero/negative should be empty", g.Name)
		}
		if g.CheckFill(0) != "" || g.CheckFill(-2) != "" {
			t.Errorf("%s: check zero/negative should be empty", g.Name)
		}
		if got := g.DotFill(1); got != g.Dot {
			t.Errorf("%s: DotFill(1)=%q", g.Name, got)
		}
	}
}

func TestDotFillAlternatesAndMatchesWidth(t *testing.T) {
	got := Unicode.DotFill(7)
	if got != "· · · ·" {
		t.Fatalf("got %q", got)
	}
	if n := len([]rune(got)); n != 7 {
		t.Fatalf("width %d, want 7", n)
	}
}

func TestASCIIGlyphsAreASCII(t *testing.T) {
	for _, s := range []string{ASCII.Slant, ASCII.Dot, ASCII.Check, ASCII.Block} {
		for _, r := range s {
			if r > 127 {
				t.Fatalf("non-ASCII glyph %q in ASCII set", s)
			}
		}
	}
}
