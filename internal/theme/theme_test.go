package theme

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func strip(s string) string { return ansiRE.ReplaceAllString(s, "") }

func withProfile(t *testing.T, p termenv.Profile) {
	t.Helper()
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(p)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
}

func TestGradientEndpointsAndMidpoint(t *testing.T) {
	if got := GradientAt(GradientStops, 0); got != "#3B82F6" {
		t.Fatalf("start=%s", got)
	}
	if got := GradientAt(GradientStops, 1); got != "#34D399" {
		t.Fatalf("end=%s", got)
	}
	if got := GradientAt(GradientStops, 0.5); got != "#22D3EE" {
		t.Fatalf("mid should be cyan, got %s", got)
	}
}

func TestGradientAtClampsAndHandlesFewStops(t *testing.T) {
	if GradientAt(GradientStops, -1) != GradientAt(GradientStops, 0) {
		t.Fatal("below 0 should clamp")
	}
	if GradientAt(GradientStops, 2) != GradientAt(GradientStops, 1) {
		t.Fatal("above 1 should clamp")
	}
	if got := GradientAt([]string{"#000000"}, 0.7); got != "#000000" {
		t.Fatalf("single stop: %s", got)
	}
	if got := GradientAt(nil, 0.5); got != Blue {
		t.Fatalf("no stops: %s", got)
	}
}

func TestGradientKeepsTextAndSpaces(t *testing.T) {
	withProfile(t, termenv.TrueColor)
	in := "ab cd\nxy"
	out := Gradient(in)
	if strip(out) != in {
		t.Fatalf("text changed: %q", strip(out))
	}
	if !strings.Contains(out, "\x1b[38;2;59;130;246m") {
		t.Fatalf("first rune should be blue: %q", out)
	}
}

func TestFallbackProfiles(t *testing.T) {
	cases := []struct {
		name    string
		profile termenv.Profile
		want    string // substring expected in the escape sequence
	}{
		{"truecolor", termenv.TrueColor, "38;2;"},
		{"256", termenv.ANSI256, "38;5;"},
		{"16", termenv.ANSI, "\x1b[3"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			withProfile(t, c.profile)
			out := Fg(Green).Render("x")
			if c.name == "16" {
				// Basic ANSI: \x1b[3Xm or bright \x1b[9Xm, never extended 38;.
				if !regexp.MustCompile(`\x1b\[(3|9)[0-7]m`).MatchString(out) || strings.Contains(out, "38;") {
					t.Fatalf("16-colour: got %q", out)
				}
			} else if !strings.Contains(out, c.want) {
				t.Fatalf("%s: got %q want substring %q", c.name, out, c.want)
			}
			if strip(out) != "x" {
				t.Fatalf("text lost: %q", out)
			}
		})
	}
}

func TestNoColourProfileEmitsPlainText(t *testing.T) {
	withProfile(t, termenv.Ascii)
	if got := Fg(Red).Render("danger"); got != "danger" {
		t.Fatalf("expected no escapes, got %q", got)
	}
	if got := Gradient("hi"); got != "hi" {
		t.Fatalf("gradient should be plain, got %q", got)
	}
}

func TestPickGlyphs(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"utf8 lang", map[string]string{"LANG": "en_US.UTF-8"}, "unicode"},
		{"utf8 lc_all wins", map[string]string{"LC_ALL": "C", "LANG": "en_US.UTF-8"}, "ascii"},
		{"utf8 no dash", map[string]string{"LANG": "en_US.utf8"}, "unicode"},
		{"posix locale", map[string]string{"LANG": "C"}, "ascii"},
		{"nothing set", map[string]string{}, "ascii"},
		{"forced ascii", map[string]string{"LANG": "en_US.UTF-8", "DOCKER_DUDE_ASCII": "1"}, "ascii"},
		{"linux console", map[string]string{"LANG": "en_US.UTF-8", "TERM": "linux"}, "ascii"},
	}
	for _, c := range cases {
		if got := pickGlyphs(env(c.env)).Name; got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}
