# docker dude

A terminal UI for Docker Compose that shows what is running and teaches the CLI as you use it.

```
     __         __                __        __
 ___/ /__  ____/ /_____ ____  ___/ /_ _____/ /__
/ _  / _ \/ __/  '_/ -_) __/ / _  / // / _  / -_)
\_,_/\___/\__/_/\_\\__/_/    \_,_/\_,_/\_,_/\__/
```

## Requirements

- Docker with the Compose v2 plugin (2.20.0 or newer). Docker Desktop includes it.
- Go 1.24 to build from source.
- A terminal with colour. Unicode textures and truecolor are used when available, with ASCII and 16-colour fallbacks.

## Install

```sh
make build        # writes bin/docker-dude
./bin/docker-dude
```

## Usage

The left pane lists every compose stack. The right pane lists the selected stack's containers: service, image, state, ports and container id. Press `tab` to move between panes.

Every action runs a real `docker compose` command and shows it in the log at the bottom, exactly as you could type it. Press `?` on anything for a plain-English explanation.

### Keys

| Key | Action |
|---|---|
| `up`/`down`, `j`/`k` | move selection |
| `tab` | switch between stacks and containers |
| `r` | restart the stack, or the selected container |
| `p` | pause, or unpause if already paused |
| `d` | down: preview what will be removed, then press `y` |
| `D` | down and delete volumes: preview, then type the stack name |
| `s` | open a shell in the selected container (`exit` returns here) |
| `?` | explain the focused item; `left`/`right` browse cards |
| `esc` | close an overlay |
| `q` / `ctrl+c` | quit |

`down` keeps your volumes (databases, uploads). Only `D` deletes them, and it will not run until you type the stack name.

### Options

| Variable | Effect |
|---|---|
| `DOCKER_DUDE_ASCII=1` | force ASCII textures |
| `NO_COLOR=1` | disable colour |

Colour and glyph fallbacks are described in [docs/theme.md](docs/theme.md).

## Development

```sh
make test         # unit and golden tests
make lint         # go vet and gofmt check
```

Golden files live in `internal/*/testdata`. Regenerate them after an intended visual change:

```sh
go test ./internal/ui ./internal/theme -update
```

An end-to-end test drives the real Docker CLI against a throwaway stack. It is skipped unless you name one, and it only ever acts on that stack:

```sh
docker compose -f path/to/throwaway.yaml up -d      # needs services "web" and "cache"
DD_E2E_STACK=<project-name> go test ./internal/ui -run E2E -v
```

## Layout

| Path | Contents |
|---|---|
| `cmd/docker-dude` | entry point |
| `internal/runner` | runs docker commands, records the exact command line |
| `internal/compose` | preflight, stack and container parsing, actions |
| `internal/explain` | plain-English explanations and error summaries |
| `internal/theme` | palette, gradient, banner, textures |
| `internal/ui` | Bubble Tea model, panes, log, overlays |
