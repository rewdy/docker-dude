# Design

## Context

Greenfield Go 1.24 repo. See proposal.md for motivation and scope. Visual direction is inspired by Charm's Crush: textured, high-personality terminal UI, in a blue/green palette.

## Goals / Non-Goals

**Goals:**
- Distinctive, textured look: dot, slant and check patterns, blue-to-green gradients.
- Every screen teaches: the exact `docker compose` command is always visible.
- Layout degrades gracefully on narrow terminals.

**Non-Goals:**
- Theming or user-configurable palettes (later polish).
- Mouse support, fuzzy search (later polish).
- Any phase 2-5 screens (images, volumes, logs, doctor).

## Decisions

### Stack: Go + Bubble Tea, shelling out to `docker compose`
Bubble Tea, Lip Gloss and Bubbles for the UI. All Docker interaction goes through the `docker compose` CLI (`--format json` where available), not the Docker SDK.
- Single binary; the compose CLI already resolves project files, profiles, overrides and `run` containers.
- Alternative: Docker SDK. Rejected: it reimplements compose project semantics.
- Alternative: Python + Textual. Rejected: needs a runtime to distribute.

### Shell access suspends the TUI
`s` hands the terminal to `docker compose exec` (via Bubble Tea's exec/suspend support) and resumes on exit.

### Banner
Rendered at the top of the main screen, with a left-to-right blue-to-green gradient (one colour per character):

```
     __         __                __        __   
 ___/ /__  ____/ /_____ ____  ___/ /_ _____/ /__ 
/ _  / _ \/ __/  '_/ -_) __/ / _  / // / _  / -_)
\_,_/\___/\__/_/\_\\__/_/    \_,_/\_,_/\_,_/\__/ 
```

Slant texture fills the space to the right of the banner. Below a minimum terminal width the banner collapses to a one-line `docker dude` title.

### Palette

| Role | Hex | Used for |
|---|---|---|
| base | `#0B1F33` | background |
| surface | `#12304D` | panels, selected row |
| blue | `#3B82F6` | borders, headings, focus |
| cyan | `#22D3EE` | gradient midpoint, links |
| green | `#34D399` | running, success |
| mint | `#A7F3D0` | text on dark |
| dim | `#5B7A99` | texture, hints |
| amber | `#F59E0B` | caution, warnings (e.g. stale, `down` preview) |
| red | `#F87171` | destructive actions, typed-confirmation prompts, errors |

Amber and red are used sparingly; everything else stays blue and green.

Gradient: blue -> cyan -> green. Colours degrade to the nearest ANSI-256 or 16-colour value on limited terminals.

### Textures

| Texture | Glyphs | Where |
|---|---|---|
| Slant | `╱╱╱` | beside the banner, section title bars |
| Dots | `· · ·` | empty panels and empty states ("no stacks running") |
| Check | `▚▚▚` | scrollbar track, progress bars |
| Solid | blocks / filled background | focused item only, so focus stands out against textures |

### Main screen layout (first pass)

```
     __         __                __        __
 ___/ /__  ____/ /_____ ____  ___/ /_ _____/ /__   //////////////////////
/ _  / _ \/ __/  '_/ -_) __/ / _  / // / _  / -_)  //////////////////////
\_,_/\___/\__/_/\_\\__/_/    \_,_/\_,_/\_,_/\__/   //////////////////////

 STACKS ////////////////     CONTAINERS - vylor-chat-api //////////////////
 > vylor-chat-api   4 up     SERVICE      IMAGE            STATE   PORTS
   other-stack      2 up     redis        valkey:8-alpine  up      6380>6379
   . . . . . . . . . .      nginx        nginx:alpine     up      80>80
   . . . . . . . . . .      swagger-ui   swagger-ui:lat.  up      8080
   . . . . . . . . . .      chat-api     (built)          up      8898>5000

 LOG ///////////////////////////////////////////////////////////////////////
 $ docker compose -p vylor-chat-api restart redis            ok  1.2s

 d down  p pause  r restart  s shell  ? explain   [checker bar] 1/2  q quit
```

- Left pane: stacks. Right pane: containers of the selected stack (service, image, state, ports; id on wide terminals).
- Bottom: command log (last commands, status, duration), then a key hint bar.
- Layout is a first pass and expected to change once real data is on screen.

### Keymap (first pass)

| Key | Action |
|---|---|
| `up`/`down`, `j`/`k` | move selection |
| `tab` | switch pane |
| `d` | down (dry-run preview, then confirm) |
| `p` | pause / unpause toggle |
| `r` | restart |
| `s` | shell into selected container |
| `?` | plain-English explainer for the focused item or action |
| `q` | quit |

### Confirmation tiers
Restart: none. `down`: single keypress after a dry-run preview. `down -v` or image removal: type the stack name.

## Risks / Trade-offs

- [Gradient and Unicode texture glyphs render poorly on some terminals/fonts] -> ANSI-256/16-colour fallback; ASCII fallback texture set selected at startup.
- [Heavy texture hurts readability of data] -> textures only in chrome and empty space, never behind table text.
- [Blue/green alone cannot signal caution or danger] -> amber (caution) and red (destructive/error) accents, used sparingly. Chosen over a hatched-border texture for danger.
- [`docker compose` JSON output varies across versions] -> pin a minimum supported compose version and check it on startup.
