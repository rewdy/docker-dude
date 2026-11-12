package theme

import (
	"os"
	"strings"
	"testing"
)

// docs/theme.md must list every palette colour and glyph the code defines.
func TestThemeDocMatchesCode(t *testing.T) {
	b, err := os.ReadFile("../../docs/theme.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)

	for name, hex := range map[string]string{
		"base": Base, "surface": Surface, "blue": Blue, "cyan": Cyan, "green": Green,
		"mint": Mint, "dim": Dim, "amber": Amber, "red": Red,
	} {
		if !strings.Contains(doc, "`"+hex+"`") {
			t.Errorf("docs/theme.md missing %s %s", name, hex)
		}
	}
	for _, g := range []Glyphs{Unicode, ASCII} {
		for _, s := range []string{g.Slant, g.Dot, g.Check, g.Block} {
			if !strings.Contains(doc, "`"+s+"`") {
				t.Errorf("docs/theme.md missing %s glyph %q", g.Name, s)
			}
		}
	}
	if !strings.Contains(doc, "49") {
		t.Error("docs/theme.md should state the banner width")
	}
}

func TestBannerArtMatchesDeclaredSize(t *testing.T) {
	lines := strings.Split(bannerArt, "\n")
	if len(lines) != BannerHeight {
		t.Fatalf("height %d != %d", len(lines), BannerHeight)
	}
	widest := 0
	for i, l := range lines {
		n := len([]rune(l))
		if n > BannerWidth {
			t.Errorf("line %d is %d wide, exceeds %d", i, n, BannerWidth)
		}
		widest = max(widest, n)
	}
	// Lines have ragged trailing spaces (Banner pads them), so check the widest.
	if widest != BannerWidth {
		t.Errorf("widest line is %d, BannerWidth is %d", widest, BannerWidth)
	}
}
