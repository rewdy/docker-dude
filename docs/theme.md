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
