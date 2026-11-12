// Package theme holds docker-dude's palette, gradient and texture helpers.
package theme

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Palette (hex). Blue/green carry the brand; amber/red are for caution and danger only.
const (
	Base    = "#0B1F33"
	Surface = "#12304D"
	Blue    = "#3B82F6"
	Cyan    = "#22D3EE"
	Green   = "#34D399"
	Mint    = "#A7F3D0"
	Dim     = "#5B7A99"
	Amber   = "#F59E0B"
	Red     = "#F87171"
)

// Fg returns a foreground style for a hex colour. lipgloss downgrades it to
// 256/16 colours (or none) according to the terminal's colour profile.
func Fg(hex string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)) }

type rgb struct{ r, g, b uint8 }

func parseHex(h string) rgb {
	var c rgb
	_, _ = fmt.Sscanf(strings.TrimPrefix(h, "#"), "%02x%02x%02x", &c.r, &c.g, &c.b)
	return c
}

func (c rgb) hex() string { return fmt.Sprintf("#%02X%02X%02X", c.r, c.g, c.b) }

func lerp(a, b rgb, t float64) rgb {
	mix := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return rgb{mix(a.r, b.r), mix(a.g, b.g), mix(a.b, b.b)}
}

// GradientStops is the brand gradient: blue -> cyan -> green.
var GradientStops = []string{Blue, Cyan, Green}

// GradientAt returns the hex colour at position t in [0,1] along the stops.
func GradientAt(stops []string, t float64) string {
	if len(stops) == 0 {
		return Blue
	}
	if len(stops) == 1 || t <= 0 {
		return parseHex(stops[0]).hex()
	}
	if t >= 1 {
		return parseHex(stops[len(stops)-1]).hex()
	}
	seg := t * float64(len(stops)-1)
	i := int(seg)
	return lerp(parseHex(stops[i]), parseHex(stops[i+1]), seg-float64(i)).hex()
}

// Gradient colours s one rune at a time, left to right, along the brand
// gradient. Spaces are left uncoloured. Multi-line input is coloured per line
// using the widest line so columns line up across lines.
func Gradient(s string) string {
	lines := strings.Split(s, "\n")
	width := 0
	for _, l := range lines {
		if n := len([]rune(l)); n > width {
			width = n
		}
	}
	var b strings.Builder
	for li, l := range lines {
		if li > 0 {
			b.WriteByte('\n')
		}
		for i, r := range []rune(l) {
			if r == ' ' {
				b.WriteRune(r)
				continue
			}
			t := 0.0
			if width > 1 {
				t = float64(i) / float64(width-1)
			}
			b.WriteString(Fg(GradientAt(GradientStops, t)).Render(string(r)))
		}
	}
	return b.String()
}

// Glyphs is a texture glyph set.
type Glyphs struct {
	Slant string // diagonal fill
	Dot   string // dot pattern
	Check string // check pattern
	Block string // solid
	Name  string
}

// Unicode is the full-fidelity glyph set.
var Unicode = Glyphs{Slant: "╱", Dot: "·", Check: "▚", Block: "█", Name: "unicode"}

// ASCII is the fallback for terminals without Unicode support.
var ASCII = Glyphs{Slant: "/", Dot: ".", Check: "#", Block: "#", Name: "ascii"}

// DetectGlyphs picks Unicode when the locale advertises UTF-8, otherwise ASCII.
// Setting DOCKER_DUDE_ASCII=1 forces ASCII.
func DetectGlyphs() Glyphs {
	return pickGlyphs(os.Getenv)
}

func pickGlyphs(env func(string) string) Glyphs {
	if env("DOCKER_DUDE_ASCII") != "" {
		return ASCII
	}
	if t := env("TERM"); t == "linux" || t == "dumb" {
		return ASCII
	}
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := env(k); v != "" {
			if strings.Contains(strings.ToLower(v), "utf-8") || strings.Contains(strings.ToLower(v), "utf8") {
				return Unicode
			}
			return ASCII
		}
	}
	return ASCII
}

// SlantFill returns n glyphs of diagonal texture.
func (g Glyphs) SlantFill(n int) string { return strings.Repeat(g.Slant, max(n, 0)) }

// DotFill returns a dotted line of width n: "· · · ·" (alternating glyph and space).
func (g Glyphs) DotFill(n int) string {
	if n <= 0 {
		return ""
	}
	var b strings.Builder
	for i := range n {
		if i%2 == 0 {
			b.WriteString(g.Dot)
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// CheckFill returns a checker pattern of width n.
func (g Glyphs) CheckFill(n int) string { return strings.Repeat(g.Check, max(n, 0)) }
