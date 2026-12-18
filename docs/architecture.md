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

### Wiping a stack

- **`down --rmi all` untags images other projects use.** Probed with a throwaway image: the tag disappears and the other project must re-pull, and the dry run does not say which images are shared. The wizard removes images one at a time with `docker image rm` and first asks Docker which containers outside the stack (by compose project label, not by name) use each image; those images are kept and listed. If that check fails the image is kept.
- **`down --rmi local` is project-scoped** (it removed only the stack's own dangling images and left another project's), but explicit removal is used so the preview shows every command.
- **Volume sizes come from `docker system df -v`**, matched by the compose project label. An empty volume reports `0B`; a size that cannot be parsed makes the total unknown rather than zero (`df_v.json`, `df_totals.ndjson`). When `df -v` fails, the wizard still gets the stack's volume names from a label-filtered `docker volume ls` and leaves sizes unknown, so the volumes option stays usable.
- **The build cache is machine-wide.** `docker builder prune -f` affects every project, so the wizard says so beside the option and in its explainer.
- **The stack's files are captured before the first destructive step.** The stack leaves `compose ls` the moment its containers are removed, so later steps (fetch, start) could not find it otherwise.
- **Nothing is removed unless starting again can work.** The environment check and image listing run first; an unset variable refuses before any state changes.

### Terminal behaviour found by driving the real binary

- A command inside an explainer card is wrapped between words with a `\` continuation, never mid-flag, so it can still be pasted. Cards taller than the room scroll and mark the end, rather than cropping the fix command.
- The status line is one row and is cut at the right edge, so refusals and failures state the outcome first ("Nothing was changed.") and the cause after.
- Destructive prompts and the interruption notes are pinned: only the command list shrinks on a short terminal. Below 17 rows the full banner collapses to a one-line title so the screen never scrolls.

## Volumes

Each statement below was observed against the real CLI; fixtures are in `internal/compose/testdata`.

- **`docker system df -v` is the only source of per-volume size and link count** (`df_volumes.json`). `docker volume ls` prints `N/A` for both (`volume_ls.ndjson`), so it can give names and labels but no sizes. If `df -v` fails, the list falls back to `volume ls` with every size unknown, and usage comes from the `dangling` filter.
- **`volume ls` has no creation date.** One `docker volume inspect` over all names returns `CreatedAt` for every volume (`volume_inspect.json`). A failing or unparseable date leaves the age unknown and never fails the list.
- **A stopped container still counts as a user.** `Links` is 1 for a volume held only by a stopped container, it is absent from `volume ls -f dangling=true` (`volume_ls_dangling.txt`), and `volume rm` refuses it with `volume is in use` (`rm_stderr.txt`). "In use" therefore means "Docker will refuse to delete it".
- **The compose project label is the only owner signal.** Volumes without it have no owner, and Docker cannot say who made them.
- **Anonymous volumes have 64-character hexadecimal names.**
- **A volume's files are not readable from the host** (Docker Desktop keeps them in a VM), so peek runs `docker run --rm --network none -v NAME:/v:ro HELPER du -ak -d1`. The mount is read-only, so it works on a volume a running container is using (`peek_data.txt`, `peek_empty.txt`, `peek_odd_names.txt` for names with spaces and dotfiles). The helper is an image already on the machine; the app never pulls one.
- **`docker run -v NAME` silently creates a volume that does not exist.** Found by the live test: peeking at a missing volume reported it as empty and left a new volume behind. Peek therefore checks the volume exists first.
- **`volume rm a b c` continues past a failure**: it prints each removed name on stdout, each failure on stderr, and exits 1 (`rm_stdout.txt`, `rm_stderr.txt`). The app instead removes one volume per command so every command is logged and each failure is attributed.
- **`volume prune` deletes whatever is unused at that moment**, which can differ from what the user saw, so it is never used.
- **Usage is re-read immediately before deleting.** A volume that gained a container since it was marked is skipped and named; Docker's own refusal is reported as a skip, not a failure. If the re-read itself fails, the volume is skipped with that reason rather than deleted on the assumption that Docker will refuse it.

### Opt-in test against real volumes

`DD_E2E_VOLUMES=ddv-live-data,ddv-live-used,ddv-live-empty go test ./internal/compose -run VolumesLive` lists, peeks and removes throwaway volumes. Every name must start with `ddv-` or the test stops, so it cannot touch a real volume.

### Found by driving the real binary against a real machine

- **A table wider than its pane pushes the whole screen past the terminal edge.** The volumes table fit at 80 columns but was 60 wide in a 27-column pane (a 50-column terminal). Columns now drop AGE, OWNER and SIZE first, then the volume name shrinks to a floor, then STATUS, so a row is never wider than its pane.
- **A long warning can push the confirmation prompt off the screen.** lipgloss wraps a long row inside the box after the row budget was spent, so the box grew and the prompt fell off the bottom. Modal rows are wrapped before they are budgeted (`fitRowsW`), so only the volume list shrinks and the warning and typed prompt always stay.
- **"all unused" must be a claim about the volumes, not about two matching byte totals.** An empty volume in use leaves the unused total equal to the total; the summary said "all unused" with a volume in use. It now says `1 in use`.
- **A driver that sends keys must be unable to send a destructive one against the wrong target.** The end-to-end drive filters to its own throwaway stack first and aborts if the filter is ever not that stack or a real volume appears on screen; the read-only drive against the real machine can only send keys from a fixed read-only set.
