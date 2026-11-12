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

## Image freshness

### Compose and buildx behaviours relied on

Each statement below was observed against the real CLI; the fixtures are in `internal/compose/testdata`.

- **Compose never re-pulls a tag that exists locally.** A service on `nginx:alpine` keeps its old image until `pull` is run, so age and an upstream comparison are the only signals (`images_stack.json`, `inspect_fx.json`).
- **A running container keeps the image it was created from.** `restart` does not switch to a newly pulled image; only recreating does. The container's `com.docker.compose.image` label holds its image ID (`ps_fx.ndjson`), compared with the ID the reference resolves to now.
- **Unset variables are only a warning.** `${VAR}` in an image name renders as an empty string (`/nginx:alpine`), `config` exits 0, and `pull` then fails on the blank reference (`warn_unset.txt`, `images_unset.txt`, `pull_unset.txt`). `CheckEnv` parses the warning and also rejects any resolved reference that is blank or starts with `/`, in case the warning text changes.
- **Commands need the stack's files.** `pull`, `build` and `up` cannot find a stack from the app's working directory. `Stack.Base()` prefixes every command with `-p`, each `-f` and `--project-directory`. `restart`, `pause` and `down` work from the project label alone.
- **`docker image inspect` exits 1 if any reference is missing but still prints the ones it found** (`inspect_partial.json`, `inspect_partial.err`). `InspectImages` treats that as success.
- **A bare image name matches its `:latest` tag**, and a registry port is not a tag (`reg.io:443/app` is `:latest`). `normalizeRef` handles both.
- **A single-platform pull records the platform manifest's digest, not the index's.** `CheckUpstream` therefore compares the registry's index digest and the digest for the local platform (`bx_manifest_index.json`).
- **`docker buildx imagetools inspect` is read-only** and works through the GitLab dependency proxy and Docker Hub. Failures are distinguishable: `not found` (missing tag), `no such host` (network) and `unknown command` (no buildx), mapped to reasons in `classify` (`bx_notfound.txt`, `bx_nohost.txt`).
- **A stack disappears from `compose ls` once its containers are removed**, so anything that removes containers then starts them again must carry the stack's files itself.

### Opt-in tests that touch the network

`DD_E2E_NET=1 go test ./internal/compose -run Live` checks real registries, read-only.
