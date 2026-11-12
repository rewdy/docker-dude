# Architecture

docker-dude shells out to `docker compose`; it does not use the Docker SDK. The compose CLI already resolves project files, overrides, profiles and `run` containers, and `--format json` is parseable.

## Data flow

```
tick / action -> Backend (stacks, containers) -> messages -> Model -> View
user key      -> Actions (restart, pause, down, shell) -> ActionDoneMsg -> log + refresh
```

- `runner.Executor` is the only thing that runs `docker`. Every result carries the exact argv, which the command log displays.
- `ui.Backend` (reads) and `ui.Actions` (writes) are interfaces, and `ui.Clock` schedules ticks. Tests substitute fakes, so the model is tested without Docker or timers.
- Polling never writes to the command log. Only user-initiated commands do.

## Compose CLI behaviours that shaped the code

- `compose ps --format json` emits one JSON object per line, not an array. `ParseContainers` accepts both.
- Labels arrive as one comma-joined string, and values can contain commas (`config_files`). `label()` ends a value at the next `key=` boundary.
- Whether a service is built locally cannot be told from its image name. `ListContainers` reads `compose config --format json` and checks for a `build` section, and degrades to "not built" if the files have moved.
- `compose ls -a` lists a stack only while it has containers. A stack disappears after `down`.
- `down --dry-run` prints `Container X Removed` lines and reports shared networks as `Resource is still in use`. `ParsePreview` separates what will be removed from what is left alone.
- Containers from `compose run` carry `com.docker.compose.oneoff=True` and cannot be targeted by service, so actions on them are refused with an explanation.
- A shell exits non-zero whenever its last command failed or on ctrl-c, so that is not treated as a failed action. Whether a container has a shell is checked first with a non-interactive probe, instead of guessing from an exit code.

## Safety rules

- `down` always previews with `--dry-run` first. Deleting volumes additionally requires typing the stack name exactly (case-sensitive).
- The end-to-end test acts only on the stack named in `DD_E2E_STACK` and stops if the selection is anything else.
- Fixtures in `internal/compose/testdata` come from real compose output with local paths replaced.

## Testing notes

- Golden files render without colour (`termenv.Ascii`) so they stay readable. Regenerate with `-update`.
- The model test helper `run` feeds commands back as messages until the model settles and fails if it never does, which catches refresh loops.
- Driving the real binary needs a pty that answers the terminal queries Bubble Tea sends (`OSC 11` background colour and `CSI 6n` cursor position), otherwise it waits for a reply and shows nothing.
