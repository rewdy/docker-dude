package theme

import (
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestPaintReappliesBackgroundAfterEveryReset(t *testing.T) {
	withProfile(t, termenv.TrueColor)
	bg := "\x1b[48;2;11;31;51m" // Base = #0B1F33

	in := Fg(Green).Render("ok") + " plain " + Fg(Red).Render("bad") + " tail"
	out := Paint(in, 40, 1)

	if !strings.HasPrefix(out, bg) {
		t.Fatalf("line must start on the background: %q", out)
	}
	if strings.Count(out, "\x1b[0m") != strings.Count(out, "\x1b[0m"+bg)+1 { // final reset ends the line
		t.Fatalf("a reset is not followed by the background: %q", out)
	}
	if strip(out) != in2plain(in)+strings.Repeat(" ", 40-lipgloss.Width(in)) {
		t.Fatalf("text or padding wrong: %q", strip(out))
	}
}

func in2plain(s string) string { return strip(s) }

func TestPaintPadsToFullScreen(t *testing.T) {
	withProfile(t, termenv.TrueColor)
	out := Paint("ab\ncdef", 10, 5)
	lines := strings.Split(out, "\n")
	if len(lines) != 5 {
		t.Fatalf("height: %d lines", len(lines))
	}
	for i, l := range lines {
		if w := lipgloss.Width(l); w != 10 {
			t.Errorf("line %d is %d wide, want 10", i, w)
		}
		if !strings.HasPrefix(l, "\x1b[48;2;11;31;51m") {
			t.Errorf("line %d lacks the background: %q", i, l)
		}
	}
}

func TestPaintLeavesTallerContentAlone(t *testing.T) {
	withProfile(t, termenv.TrueColor)
	if n := len(strings.Split(Paint("a\nb\nc", 4, 2), "\n")); n != 3 {
		t.Fatalf("content must not be truncated: %d lines", n)
	}
}

func TestPaintIsNoOpWithoutColour(t *testing.T) {
	withProfile(t, termenv.Ascii)
	in := "plain\ntext"
	if got := Paint(in, 20, 6); got != in {
		t.Fatalf("NO_COLOR output must be untouched: %q", got)
	}
}

func TestPaintDegradesToBasicColours(t *testing.T) {
	for _, p := range []termenv.Profile{termenv.ANSI256, termenv.ANSI} {
		withProfile(t, p)
		out := Paint("x", 3, 1)
		if !strings.HasPrefix(out, "\x1b[4") && !strings.HasPrefix(out, "\x1b[10") {
			t.Errorf("profile %v: no background escape: %q", p, out)
		}
		if p == termenv.ANSI && strings.Contains(out, "48;2;") {
			t.Errorf("16-colour terminal got a truecolor escape: %q", out)
		}
	}
}

// Readability is the point of owning the background, so the text colours must
// stay legible on it. WCAG AA for normal text is 4.5:1; Dim is used for
// textures and secondary hints, where 3:1 is the floor.
func TestPaletteContrastOnBase(t *testing.T) {
	text := map[string]string{"mint": Mint, "green": Green, "cyan": Cyan, "amber": Amber, "red": Red, "blue": Blue}
	for name, hex := range text {
		if r := contrast(hex, Base); r < 4.5 {
			t.Errorf("%s %s on base is %.2f:1, below 4.5:1", name, hex, r)
		}
	}
	if r := contrast(Dim, Base); r < 3.0 {
		t.Errorf("dim %s on base is %.2f:1, below 3:1", Dim, r)
	}
	t.Logf("dim on base: %.2f:1, blue on base: %.2f:1, mint on surface: %.2f:1",
		contrast(Dim, Base), contrast(Blue, Base), contrast(Mint, Surface))
	if r := contrast(Mint, Surface); r < 4.5 {
		t.Errorf("selected-row text (mint on surface) is %.2f:1", r)
	}
}

func luminance(hex string) float64 {
	c := parseHex(hex)
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.r) + 0.7152*lin(c.g) + 0.0722*lin(c.b)
}

func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}
