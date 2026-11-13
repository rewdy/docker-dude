# Theme

Source: `internal/theme`. Blue and green carry the brand; amber and red appear only for caution and danger.

## Palette

| Role | Hex | Used for |
|---|---|---|
| base | `#0B1F33` | background |
| surface | `#12304D` | panels, selected row |
| blue | `#3B82F6` | borders, headings, focus |
| cyan | `#22D3EE` | gradient midpoint, links |
| green | `#34D399` | running, success |
| mint | `#A7F3D0` | text on dark |
| dim | `#5B7A99` | texture, hints |
| amber | `#F59E0B` | caution, warnings |
| red | `#F87171` | destructive actions, errors |

Green means running or success, amber caution, red destructive or error.

In the images view the status column uses the same meanings: green `current`, amber `newer available` and `pulled, not recreated`, red `not on disk`, blue `built locally`, and dim `unknown` (amber once the image is over 60 days old with no registry answer).

In the volumes view the status column uses the same meanings: green `in use`, amber `unused, stack is down`, mint `unused`, dim `unknown`; an unknown size is amber because it is treated as data, and an empty (0B) volume is dim.

## Background

Every screen is painted edge to edge on `base` (`#0B1F33`), so the app reads the same whatever the user's terminal theme is (`theme.Paint`). Each line is padded to the terminal width and the screen to its height, and the background is re-applied after every style reset so no segment falls back to the terminal's own colour. With colour off (`NO_COLOR`, non-TTY) nothing is painted.

All text colours are tested for contrast on `base`: at least 4.5:1 for text, 3:1 for the `dim` texture and hint colour, and 4.5:1 for `mint` on `surface` (the selected row).

## Gradient

Blue -> cyan -> green, left to right, one colour per character (`theme.Gradient`). Spaces stay uncoloured.

## Banner

`theme.Banner(width, glyphs)` draws the 5-line, 49-column banner with the gradient and slant texture to its right. Below 49 columns it collapses to a one-line `docker dude` title.

## Textures

| Texture | Unicode | ASCII | Where |
|---|---|---|---|
| Slant | `╱` | `/` | beside the banner, section title bars |
| Dots | `·` | `.` | empty panels and empty states |
| Check | `▚` | `#` | scrollbar track, progress bars |
| Solid | `█` | `#` | focused item only |

Textures live in chrome and empty space, never behind table text.

## Fallbacks

- **Colour:** lipgloss downgrades hex colours to the nearest ANSI-256 or 16-colour value by terminal profile, and emits plain text when colour is off (`NO_COLOR`, non-TTY).
- **Glyphs:** Unicode when `LC_ALL`, `LC_CTYPE` or `LANG` (first one set) names UTF-8, otherwise ASCII. `TERM=linux` or `dumb` forces ASCII. `DOCKER_DUDE_ASCII=1` forces ASCII.
