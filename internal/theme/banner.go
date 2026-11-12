package theme

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// bannerArt is the brand banner (5 lines, 49 columns).
const bannerArt = `     __         __                __        __
 ___/ /__  ____/ /_____ ____  ___/ /_ _____/ /__
/ _  / _ \/ __/  '_/ -_) __/ / _  / // / _  / -_)
\_,_/\___/\__/_/\_\\__/_/    \_,_/\_,_/\_,_/\__/
                                                 `

// BannerWidth is the width of the banner art in columns.
const BannerWidth = 49

// BannerHeight is the number of lines in the banner art.
const BannerHeight = 5

// minFillWidth is the least slant fill worth drawing beside the banner.
const minFillWidth = 6

const fallbackTitle = "docker dude"

// Banner renders the header for a terminal of the given width.
//
// Wide enough: the gradient banner with slant texture filling the space to its
// right. Narrower than the banner: a one-line "docker dude" title (gradient)
// padded with slant texture. The result has no trailing newline.
func Banner(width int, g Glyphs) string {
	if width < BannerWidth {
		return collapsedTitle(width, g)
	}
	art := strings.Split(bannerArt, "\n")
	fill := width - BannerWidth - 2 // two spaces between art and texture
	dim := Fg(Dim)

	var out []string
	for i, line := range art {
		line = padRight(line, BannerWidth)
		row := Gradient(line)
		// Texture sits on the three middle rows, like a Crush-style header band.
		if fill >= minFillWidth && i >= 1 && i <= 3 {
			row += "  " + dim.Render(g.SlantFill(fill))
		}
		out = append(out, row)
	}
	return strings.Join(out, "\n")
}

// MinHeightForBanner is the terminal height below which the full banner is not
// drawn: with the panes at their minimum size the screen needs this many rows,
// and anything shorter would scroll the top of the screen away.
const MinHeightForBanner = BannerHeight + 12

// BannerFor renders the header for a terminal of the given size: the full banner
// when there is room for it in both directions, otherwise the one-line title.
func BannerFor(width, height int, g Glyphs) string {
	if height > 0 && height < MinHeightForBanner {
		return collapsedTitle(width, g)
	}
	return Banner(width, g)
}

func collapsedTitle(width int, g Glyphs) string {
	title := Gradient(fallbackTitle)
	used := lipgloss.Width(fallbackTitle)
	fill := width - used - 1
	if fill < minFillWidth {
		return title
	}
	return title + " " + Fg(Dim).Render(g.SlantFill(fill))
}

func padRight(s string, n int) string {
	if w := len([]rune(s)); w < n {
		return s + strings.Repeat(" ", n-w)
	}
	return s
}
