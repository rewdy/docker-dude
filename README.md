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

Download the archive for your platform (macOS or Linux, arm64 or amd64) from the GitHub releases page, check it against `checksums.txt`, unpack it and put `docker-dude` on your `PATH`.

Or build from source:

```sh
make build        # writes bin/docker-dude
./bin/docker-dude
./bin/docker-dude --version
```

## Usage

The left pane lists every compose stack. The right pane lists the selected stack's containers: service, image, state, ports and container id. Press `enter` on a stack to move into its list and `esc` to go back.

Every action runs a real `docker compose` command and shows it in the log at the bottom, exactly as you could type it. Press `?` on anything for a plain-English explanation.

### Keys

| Key | Action |
|---|---|
| `up`/`down`, `j`/`k` | move selection |
| `enter` | on a stack: move into its containers (or images) |
| `esc` | go back to the stacks |
| `tab` | toggle between the two panes (same as enter / esc) |
| `r` | restart the stack, or the selected container |
| `p` | pause, or unpause if already paused |
| `d` | down: preview what will be removed, then press `y` |
| `D` | down and delete volumes: preview, then type the stack name |
| `s` | open a shell in the selected container (`exit` returns here) |
| `i` | switch the right pane between containers and **images** |
| `v` | switch the right pane to **volumes** (every volume on the machine) |
| `f` / `o` | (volumes view) cycle the filter / the sort order |
| `p` | (volumes view) peek: list a volume's files and sizes, read-only |
| `space` / `a` / `x` | (volumes view) mark a volume / mark every unused one / clear marks |
| `d` | (volumes view) delete the marked volumes, or the selected one |
| `c` | (images view) re-check every image against its registry |
| `f` | make the selected service fresh: fetch a current image, then recreate its container |
| `F` | make every service of the stack fresh |
| `W` | fresh start: guided wipe and rebuild of the selected stack |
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

## License

[MIT](LICENSE)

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

## Images view

Press `i` to see the image each service runs: how old it is, and whether a newer one exists upstream.

| Status | Meaning |
|---|---|
| `current` | the registry's copy of this tag is the one you have |
| `newer available` | the registry has a different image under this tag; Compose will not fetch it for you |
| `pulled, not recreated` | a newer image is already on disk, but the container still runs the old one |
| `built locally` | built from a Dockerfile; there is no registry copy to compare |
| `unknown` | the registry could not be checked (offline, no credentials, tag removed, no `docker buildx`); only the age is shown |
| `not on disk` | never pulled or built here |

Age is time since the image was created. With no registry answer, images older than 60 days are shown in amber. Press `?` on a row for a plain-English reason and the exact command that fixes it.

Registry checks use `docker buildx imagetools inspect`, which only reads. They run in the background (at most four at once), are cached for ten minutes, and never appear in the command log. If a compose file uses a variable that is not set where docker-dude was started, the view says which one and why it matters.

## Making images fresh

`f` (one service) and `F` (the whole stack) bring images up to date. Nothing runs until you have seen the exact commands and pressed `y`.

| Service kind | Commands, in order |
|---|---|
| pulled (`image:`) | `docker compose ... pull SERVICE`, then `docker compose ... up -d --no-deps SERVICE` |
| built (`build:`) | `docker compose ... build --pull SERVICE`, then `docker compose ... up -d --no-deps SERVICE` |

`...` stands for `-p STACK -f FILE... --project-directory DIR`, so the commands work from any directory. For several services all pulls and builds run first and the recreates last, so a failed pull never leaves the stack half updated.

- **`t`** in the plan adds `--no-cache` to every build (offered only when the plan builds something).
- **Dependencies are not restarted** (`--no-deps`). A recreated container is briefly down; volumes are kept.
- **Stopped services** get their image fetched but are not started.
- **Stops at the first failure.** A failed pull or build leaves the existing container running.
- **Refused with an unset variable.** If a compose file uses a variable that is not set where docker-dude was started, nothing is pulled, built or recreated, and the message names the variable.
- Pulls and builds may take many minutes; the interface stays usable and the status line names the current step.

## Fresh start

`W` opens a wizard that throws away what you tick and rebuilds the stack. Nothing runs until you have seen every command.

| Option | What it does | Confirmation |
|---|---|---|
| containers and networks | always removed (`docker compose ... down`) | one key |
| images | `docker image rm` for each image the stack uses | stack name |
| volumes | `down -v`: deletes the stack's named volumes, **your data** | stack name |
| build cache | `docker builder prune -f`: shared by **every project** on the machine | stack name |
| start again | fetch fresh images (`pull` / `build --pull`), then `docker compose ... up -d` | none |

Sizes are shown next to each option, or `unknown` if they could not be read. The volumes option stays usable when its size is unknown. Anything that deletes images, volumes or the build cache needs the exact stack name typed.

- **Steps run in this order:** remove containers (and volumes), remove images, clear the build cache, fetch fresh images, start. The first failure stops the run, and the result lists what ran and what did not. If the dry run of the removal fails, the plan cannot be reviewed and no confirmation is offered.
- **Images used elsewhere are kept.** An image that a container outside the stack uses is never removed (it would break the other project); it is listed as kept with the reason. If that cannot be checked the image is kept. Networks left alone by the dry run are listed as kept in the result too.
- **Nothing is removed unless starting again can work.** The compose files and their variables are checked first; an unset variable refuses the wizard before anything is touched.
- **After a failure part-way,** the stack may be down. The result says so, shows the exact failed command, and gives the `up -d` command for the original stack with its compose files.

## Volumes view

Press `v` to see every Docker volume on the machine, not only the selected stack's. The selected stack's volumes are marked with `>`.

| Column | Meaning |
|---|---|
| `VOLUME` | the volume's name; anonymous (64-character hex) volumes read `(anon) abc123def456…` |
| `STATUS` | `in use` (a container, running or stopped, refers to it), `unused`, or `unused, stack is down` (its owning stack has no containers: often a stopped project's database) |
| `SIZE` | as Docker reports it, or `unknown` (never shown as zero) |
| `OWNER` | the compose stack that made it, or `-` when Docker recorded none |
| `AGE` | time since it was created |

`f` cycles the filter (all, unused, anonymous, then each stack that owns volumes) and `o` the sort (size, age, name). The totals under the title follow the filter, so *unused* sorted by size shows what can be reclaimed. When some sizes are unknown the total reads like `2.8GB+ (1 unknown)`, a lower bound, never a smaller number presented as exact.

### Peeking

`p` on a volume lists its top-level files and folders with sizes, largest first, so an unlabelled volume can be identified before it is deleted. It runs `docker run --rm --network none -v NAME:/v:ro HELPER du ...` in a throwaway container: the volume is mounted read-only (so it is safe on a volume in use), the container has no network, and it is removed afterwards. `HELPER` is a `busybox` or `alpine` image you already have; docker-dude never pulls one. The exact command is shown on the card and in the log.

### Deleting

`space` marks a volume, `a` marks every listed unused one, `x` clears the marks, and `d` deletes the marked volumes (or the selected one if none are marked). Volumes in use cannot be marked. Marked volumes that a filter hides are kept marked but are **not** deleted, because you cannot see them.

Deleting a volume erases its data permanently. What you must do to confirm depends on what is at risk:

| Situation | Confirmation |
|---|---|
| every volume to delete is empty (`0B`) | one keypress, `y` |
| one volume holding data (or of unknown size) | its exact name |
| several volumes, any holding data | the number of volumes, e.g. `5` |

A volume whose owning stack is down gets an extra warning naming the stack. Volumes are removed one at a time with `docker volume rm NAME`; usage is checked again immediately before, and if that check fails the volume is skipped with a reason rather than removed on the assumption that Docker will refuse it. A volume that gained a container is skipped, and one failing never stops the rest. A result card lists what was removed, skipped (with the reason) and failed, and the space freed. `docker volume prune` is never used: it deletes whatever happens to be unused at that moment, which can differ from what you saw.

Sizes come from `docker system df -v`, which runs only while this view is open. If it fails, names and usage are still shown with every size unknown, and the view says why.

## Layout

| Path | Contents |
|---|---|
| `cmd/docker-dude` | entry point |
| `internal/runner` | runs docker commands, records the exact command line |
| `internal/compose` | preflight, stack and container parsing, actions |
| `internal/explain` | plain-English explanations and error summaries |
| `internal/fresh` | image freshness status, age, and the cached upstream checker |
| `internal/theme` | palette, gradient, banner, textures |
| `internal/ui` | Bubble Tea model, panes, log, overlays |
