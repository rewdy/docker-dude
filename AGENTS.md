# AGENTS.md — docker-dude

## Purpose and non-negotiables

- Go 1.24.13 terminal UI (`bubbletea` + `lipgloss`) for Docker Compose: browse stacks, containers, images, volumes, and run real `docker compose` commands while showing the exact command line.
- **No Docker SDK.** Every Docker interaction goes through `runner.Executor` (`internal/runner`), which captures argv, stdout, stderr, exit code, and duration. `Result.OK()` means "started and exited 0".
- README and `docs/` are contracts enforced by tests (see "Docs are executable"); treat documentation edits as implementation work.
- Safety is a product feature: destructive flows preview first and require typed confirmation scaled to the data at risk. `docker volume prune` is never used; the fresh-start wizard never emits `down --rmi`.

## Commands

| Command | Purpose |
|---|---|
| `make build` | Build `./bin/docker-dude` (ignored by git) |
| `./bin/docker-dude` | Run the TUI; needs Docker with Compose v2 >= 2.20 |
| `make test` | `go test ./...` (all unit, golden, and doc-consistency tests) |
| `make lint` | `go vet ./...` plus a `gofmt -l .` check |
| `go test ./internal/ui ./internal/theme -update` | Regenerate golden files after an intended visual change |
| `go test ./internal/ui -run <name> -v` | Run one UI test |

Environment switches: `DOCKER_DUDE_ASCII=1` forces ASCII glyphs, `NO_COLOR=1` disables colour, and `LC_ALL`/`LC_CTYPE`/`LANG` (first set) decide Unicode vs ASCII; `TERM=linux|dumb` forces ASCII. See `docs/theme.md`.

Opt-in tests that touch the real machine (all skipped by default; read the guard in the test before running):

| Command | Guard |
|---|---|
| `DD_E2E_STACK=<project> go test ./internal/ui -run E2E -v` | Throwaway compose project with services `web` and `cache`, already up |
| `DD_E2E_NET=1 go test ./internal/compose -run Live -v` | Real registries, read-only (`buildx imagetools inspect`) |
| `DD_E2E_VOLUMES=ddv-... go test ./internal/compose -run VolumesLive -v` | Comma-separated throwaway volumes; every name must start with `ddv-` |


## Code layout

| Path | Role |
|---|---|
| `cmd/docker-dude/main.go` | Entry point; starts `ui.Default()` in the alt screen |
| `internal/runner` | The only Docker command runner; `Docker` (real) and `Fake` (tests) |
| `internal/compose` | CLI output parsing, `Stack` command args, actions, plans, volumes, peek, removal, env checks |
| `internal/ui` | Root Bubble Tea `Model`, panes, log, modal/overlay flows, screens, view-specific adapters |
| `internal/explain` | Plain-English explainer cards and failure summaries, keyed by string constants |
| `internal/fresh` | Cached, concurrency-capped upstream image check |
| `internal/theme` | Palette, glyph detection, banner, gradient, texture, full-screen background paint |
| `internal/*/testdata` | Captured CLI output (`.json`, `.ndjson`, `.txt`, `.err`) and `.golden` screen files |
| `docs/architecture.md` | Observed Docker/CLI behaviours that shaped the code; safety and testing notes |
| `docs/theme.md` | Palette, glyph, banner, and fallback rules |
| `openspec/` | Spec-driven workflow artifacts (see "OpenSpec workflow") |

## Architecture and control flow

```
tick / user key -> Backend reads / Actions writes -> tea.Msg -> ui.Model -> View
docker CLI <-> runner.Executor <-> internal/compose <-> ui adapters <-> ui.Model
```

- `ui.Model` (`internal/ui/model.go`) is the root value model. `Model.Update` dispatches one message type per async operation (`stacksMsg`, `containersMsg`, `volumesMsg`, `imagesMsg`, `ActionDoneMsg`, plan/wipe/delete messages, ...).
- Reads use `ui.Backend`; writes use `ui.Actions`; scheduling uses `ui.Clock`. View-specific seams are `VolumeSource`, `VolumePeeker`, `VolumeRemover`, `ImageSource`, `UpstreamChecker`, and `WipeSource`. Each is an interface declared in `internal/ui`, implemented by a `Compose*` adapter over `runner.Executor`, and installed with a `WithX(...)` method. `New(be, clk, glyphs)` leaves those features nil/disabled; `Default()` wires them all to real Docker.
- `Default()` is the only production wiring; tests build models with `New` plus fake adapters. Add new features the same way: consumer-side interface + Compose adapter + `WithX` + nil-guard in the key handler.
- Poll cycle: `Init` schedules `tickMsg` every 3s; `startPoll` loads stacks, then containers. Only one cycle is in flight; `refreshAgain` re-runs it if an action finishes mid-cycle. A failing listing re-runs preflight instead of looping. Preflight failure shows an error screen with `r` retry and auto-recovery.
- **Only user-initiated commands enter the command log.** Polling, volume listing, and registry checks have their own messages and never produce `ActionDoneMsg`. This is asserted by tests; do not "simplify" it.
- Actions run off the UI goroutine in `tea.Cmd`s and end in `ActionDoneMsg` -> `record` -> log entry, failure explanation, refresh. Timeouts: 15s polling/preflight (`cmdTimeout`), 2m actions (`actionTimeout`), 30m plan steps (`PlanTimeout`), 30s volume listing, 20s peek.
- `View()` renders banner + left stack pane + right pane (containers / images / volumes) + log + status line + hint bar, then paints the whole screen on `theme.Base` via `theme.Paint`. An open modal owns the keyboard; `tallModal`s overlay whole screen rows so prompts cannot fall off a short terminal.
- `internal/compose` never stores state: functions take a context, an `Executor`, and a `Stack`/`Target` and return parsed values plus the raw `runner.Result`. `Stack.Base()` supplies `-p STACK -f FILE... --project-directory DIR` to commands that must find stack files (pull, build, up); restart/pause/down work from the project label alone.
- `fresh.Checker` (`internal/fresh`) de-duplicates in-flight requests by reference, caps concurrency at 4, caches success 10m / failure 1m, and never returns command results. Its output is an explanation, not an action.

## Conventions

- Idiomatic Go, `gofmt`-clean, `go vet`-clean; package and exported-symbol doc comments are the norm. Small value types with value receivers; pointers only for mutable tables/caches.
- DI and fakes are the default test seam. `runner.Fake` keys canned results by `strings.Join(args, " ")` and returns exit 127 with "no canned result for: ..." when unset; unexpected calls therefore fail loudly.
- Feature keys are context-sensitive: the same key can mean different things in containers, images, and volumes views. `Model.handleKey` checks modal, preflight, and volumes mode before the common switch; `volumeKey` handles the volumes view first.
- User-facing copy leads with the outcome ("Nothing was changed.") because the status line is one row and is truncated at the right edge. Command lines in cards wrap between words with `\`, never mid-flag, so they remain pasteable.
- Explainer content lives in `internal/explain` and view-specific key lists (`explainKeys`, `volumeExplainKeys`, `imageExplainKeys`). Adding a status, key, or mode means adding its card: coverage tests fail otherwise.
- Fixtures in `internal/compose/testdata` are real CLI output with local paths/stack names replaced. Add a fixture by capturing the real command and sanitising it, not by hand-writing plausible JSON.
- Golden filenames follow `screen_<state>_<width>x<height>.golden` for full screens and `<feature>_<case>.golden` for components. They are stored under `internal/ui/testdata` and `internal/theme/testdata`.
- `.gitignore` has a generated gitignore.io block; hand-maintained rules go in "Repo-specific overrides" at the bottom (`/docker-dude`, `/bin/` today).

## Safety invariants (do not weaken)

- `down` always runs `down --dry-run` first; deleting volumes additionally requires typing the exact stack name. Cancelling the preview changes nothing.
- Volume deletion: mark/select -> confirm -> `docker volume rm NAME` one volume per command; re-check usage immediately before each removal; a volume that became used is skipped, not failed; other failures do not stop the run; hidden (filtered-out) marks are never deleted; result card lists removed/skipped/failed and freed space.
- Confirmation tiers: all targets empty (`0B`) -> `y`; one with data or unknown size -> exact volume name; several -> count. Unknown size counts as data. A volume whose owning stack is down gets an extra warning.
- Peek is read-only: `docker run --rm --name ... --network none -v NAME:/v:ro HELPER ...`, uses a locally present `busybox`/`alpine` (never pulls), checks the volume exists first (`docker run -v` would silently create a missing volume), and removes a timed-out helper by name.
- Images: `f`/`F` pull/build first and recreate last (`up -d --no-deps`), stop at first failure, refuse on unset compose variables, and leave stopped services stopped. Fresh start checks env and images before removing anything, keeps images used by containers outside the stack, and warns that the build cache is machine-wide.

## Testing approach

- Table-driven tests dominate. Compose tests feed fixtures/fake results to parse and plan functions and assert exact argv via `Result.Args` / `CommandLine()`.
- UI tests use `boot(t, be)` and `run(t, m, msg)` from `internal/ui/model_test.go`: `fakeClock` never fires on its own, and `run` recursively drains resulting commands until the model settles (fails after 200 steps, catching refresh loops). Check `m.log` for what the user would see.
- Golden tests force the ASCII colour profile (`plain(t)` / `withProfile`) so output is stable; `-update` rewrites files. Fit tests render each screen at 80x24, 120x40, 100x30, 60x20, 50x18, 40x16 and assert no line exceeds the terminal; painted-screen tests assert the background survives every style reset.
- Coverage tests assert every status has wording and an explainer, every explainer placeholder is declared in `explain.Placeholders`, and destructive claims in README match actual argv.
- Driving the real binary through a pty requires answering Bubble Tea's terminal queries (`OSC 11` background colour and `CSI 6n` cursor position) or it waits forever with a blank screen. The E2E test uses the real Docker executor with a fake clock and a `safe()` guard that aborts unless the selected stack equals `DD_E2E_STACK`.

## Docs are executable

| Test | Enforces |
|---|---|
| `internal/compose/docs_test.go` | Every `.json/.ndjson/.txt/.err` fixture cited in `docs/architecture.md` still exists |
| `internal/theme/docs_test.go` | `docs/theme.md` lists every palette hex, glyph, and the banner width |
| `internal/ui/keys_doc_test.go` | README keymap covers every advertised hint; image statuses, make-fresh commands, fresh-start commands, and volume-deletion rules match code/argv |
| `internal/explain/explain_test.go`, `internal/ui/volumes_test.go`, `internal/fresh/fresh_test.go` | Every key/status has an explainer card; every card placeholder is declared in `explain.Placeholders` |

Changing keys, statuses, palette, plans, or fixtures means updating the corresponding doc in the same change.

## Gotchas

- **Pin the volume clock in tests.** `sampleVolumes()` ages derive from fixed `volNow = 2026-11-13`; any `volumeTable` a test renders must use `pinnedVolTable()` (or `newVolTable()`), never the default `time.Now`, or goldens rot as the calendar moves. Never fix drift by running `-update`.
- **CLI behaviours are already discovered** in `docs/architecture.md`; read it before designing a Docker call. Highlights: `compose ps --format json` is NDJSON; label values can contain commas; "built locally" comes from `compose config`, not the image name; `compose ls -a` drops a stack after `down`; unset `${VAR}` is only a warning and produces `/image:latest`; `docker image inspect` exits 1 while still printing found images; a bare name means `:latest` and a registry port is not a tag; single-platform pulls record the manifest digest, not the index digest.
- **Real-world Docker quirks that changed design:** a container from `compose run` (`com.docker.compose.oneoff=True`) cannot be targeted by service; a shell exits non-zero on ctrl-c or a failed last command, so shell availability is probed with `exec -T` rather than inferred from exit code; stopped containers still hold volumes ("in use" means Docker will refuse `volume rm`); the compose project label is the only volume-owner signal; volume files are inside the Docker Desktop VM, hence the container-based peek.
- Registry failures are classified by stderr text (`not found`, `no such host`, `unknown command`) into `Reason` values by `classify` in `internal/compose/remote.go`; changing that wording changes user-visible explanations.
- `gopls` reports a few unused-parameter hints and redundant type assertions in tests. They are not `go vet`/`make lint` errors; do not treat them as build breakage.
- Today's date appears in generated UI ages; never assert an exact age in a new test without pinning the clock.

## OpenSpec workflow

- Spec-driven changes live in `openspec/changes/<name>/` (`proposal.md`, `design.md`, `tasks.md`, `specs/<capability>/spec.md`, `.openspec.yaml`); completed capabilities are synced to `openspec/specs/`, and finished changes move to `openspec/changes/archive/`. `openspec/config.yaml` sets `schema: spec-driven` and has no custom rules.
- `volumes-view`, `harden-destructive-actions`, `image-freshness` and `tui-core` are archived. Read a change's `tasks.md` to see which checks were considered part of "done" for a feature.
- `openspec` CLI is installed. The `opsx` slash commands and skills are duplicated in `.claude/`, `.kiro/`, and `.crush/`; follow the one for your agent. Useful commands: `openspec status --change <name> --json`, `openspec instructions apply --change <name> --json`.
- Commit history shows the pattern: add the OpenSpec change, implement task groups in sequence (each commit names the group), then a "complete (n/n)" commit, then archive + sync. No changelog exists.

## Keeping this guide current

When you discover a non-obvious behaviour, CLI quirk, or test harness trick, add it here in the same change that relies on it; remove statements that the change makes stale. Keep project facts short and link to `docs/architecture.md` / `docs/theme.md` rather than duplicating them.
