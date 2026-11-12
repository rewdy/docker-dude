# Design

## Context

Builds on `tui-core` (not yet archived): the `runner.Executor`, `compose` adapter, `ui.Backend`/`Actions`/`Clock` seams, modal system, command log and `explain` package are reused. See proposal.md for motivation.

Observed on a real stack while designing (read-only):

- Compose does not re-pull a tag that exists locally. Three pulled images were 70+ days old.
- `docker buildx imagetools inspect <ref>` returns the registry digest through the GitLab dependency proxy and for Docker Hub. A current image (busybox) matched; the three old ones did not. Missing tags and unreachable hosts fail with distinct errors.
- A local image's `RepoDigests` entry can be compared with the remote index digest or the remote digest for the local platform; stale images matched neither.
- The `com.docker.compose.image` label on every container holds the image ID it was created from.
- Compose files can reference variables that are unset in the app's environment (`GITLAB_DEPENDENCY_PROXY` here). Compose only warns, renders `/nginx:alpine`, and `pull --dry-run` then fails on that blank reference. Acting without the variable would pull or recreate the wrong thing.
- `docker system df --format json` gives totals for images, volumes and build cache; `-v` gives per-volume sizes. The build cache (3.4 GB here) is shared by all projects.
- A stack disappears from `compose ls` once its containers are removed.

## Goals / Non-Goals

**Goals:**
- Make staleness visible without any network, and more accurate with it.
- One action that does the right thing per service, showing the exact commands first.
- A wipe-and-rebuild flow that cannot destroy data without an exact typed confirmation and cannot strand a stack it can't restart.

**Non-Goals:**
- Reading registry credentials or talking to registries directly; `docker buildx` does that.
- Detecting that a built image's base image is stale (only that it is built, and offering `--pull`).
- Streaming build or pull output into the UI (progress is the step name; raw output appears on failure).
- Any background or scheduled refresh.

## Decisions

### Freshness status is derived from two independent facts
Local facts (always available): image creation time, whether the service is built, and whether the container's image ID differs from the one its reference now resolves to. Remote fact (best effort): current / newer / unknown from the digest comparison. The status shown is, in priority order: pulled-not-recreated, newer available, built locally, current, unknown. Age is always shown, so the view is useful offline.
- Alternative: age thresholds only. Rejected: a 70-day-old pinned tag can be current, and a 2-day-old `latest` can be stale.

### Digest comparison via `docker buildx imagetools inspect`
Run `... --format '{{.Manifest.Digest}}'` for the index digest, and the per-platform digest for the local OS/arch/variant. "Current" if either equals any local `RepoDigests` digest; "newer" if the call succeeds and neither matches; "unknown" on any error or missing `buildx`.
- Alternative: registry HTTP API. Rejected: reimplements auth and credential helpers.
- Alternative: `docker pull` to compare. Rejected: mutates local state.
- Alternative: `docker compose pull --dry-run`. Rejected: observed not to consult the registry.

### Checks are bounded, deduplicated, cached and silent
At most four run at once, each with a 15 s timeout, deduplicated by reference, answers cached in memory for ten minutes, and never written to the command log (like polling). Rate limits on anonymous Docker Hub requests are the reason for dedupe and the cache.

### Recreate-needed uses the compose label
Compare the container's `com.docker.compose.image` label (already in the `ps` output the app parses) with the current ID of the service's image reference, from one `docker image inspect` per reference. No extra per-container calls.

### Make fresh is a plan, not a command
A plan is an ordered list of steps (pull, build, up) built from the stack's compose files and the per-service built/pulled flag. The modal shows the exact commands, offers a no-cache toggle when a build is present, and runs steps sequentially, stopping at the first failure so a failed pull never leads to a recreate. Recreate uses `up -d --no-deps <service>` so dependencies are not bounced, and only for services with a running or paused container.
- Alternative: `up -d --pull always`. Rejected: hides which step failed, and does not handle built services.

### Every command carries the stack's files
Plans use `-p`, each `-f` file and `--project-directory` from the stack's compose metadata. Without them compose can't find the files from the app's working directory (observed). The fresh-start wizard captures these before the first destructive step, because the stack vanishes from the list after removal.

### Environment check gates anything that changes state
Before a plan or the wizard runs, resolve the stack with the same files and parse compose's "variable is not set" warnings, with a second guard that rejects any resolved image reference beginning with `/` or empty. Either condition refuses the action and names the variable. The images view shows the same warning up front. The check is a pure parser over compose output so it can be tested from fixtures, since the exact warning text may vary by compose version.

### Long-running steps get their own timeout
Reads keep the existing 15 s timeout and actions the existing 2 minutes. Pulls and builds use a 30 minute timeout. The status line names the step and service. Output is captured and shown only on failure.

### Fresh-start wizard
A modal with option checkboxes (containers always; images, volumes, build cache; start again), live sizes and the ordered preview, built on the existing confirm styling. Steps map to `down [-v]` (dry-run first, reusing the existing preview parser), one `docker image rm` per image the stack uses when images are ticked, `builder prune -f` for the cache, then pulls or `build --pull` for each service and `up -d`. Confirmation reuses the tiers: a keypress for containers only, the typed stack name for anything that deletes data or images. The wizard's pre-flight (env check, files readable) runs before the first destructive step.
- Images are removed with explicit `docker image rm`, not `down --rmi all`. Probed: `--rmi all` untags an image that another project's container uses (the tag disappears and that project must re-pull), and its dry-run does not say which images are shared. The wizard instead finds containers outside the stack that use each image (`docker ps -a --filter ancestor=ID`, ignoring this project's label) and keeps those images, listing them with the reason.
- `down --rmi local` is project-scoped (probed: it removed only the stack's own dangling images and left another project's), but explicit removal is used for pulled and built images alike so the preview shows every command.

### Sizes
Images: sum of the stack's image sizes from `compose images`. Volumes: per-volume sizes from `system df -v`, matched by the compose project label. Build cache: the `system df` total, labelled as machine-wide. Any failure renders "unknown".

### Package layout
`internal/compose`: `images.go` (listing, local digest, remote check), `plan.go` (steps, command construction), `envcheck.go`, `sizes.go`. `internal/fresh`: status derivation and the checker (cache, concurrency). `internal/ui`: `imagesview.go`, `freshen.go`, `wizard.go`. Each is behind an interface so the model is tested with fakes, as in `tui-core`.

## Risks / Trade-offs

- [Registry rate limits or auth failures] -> status falls back to unknown with age shown; dedupe, cache and concurrency cap limit requests.
- [Digest comparison reports "newer" for a multi-arch image when only another platform changed] -> compare the local platform's digest as well as the index; accepted residual risk is a harmless extra pull.
- [Compose warning text for unset variables changes] -> second guard on resolved image names; parser tested against captured output.
- [Recreate interrupts a service] -> plan states it before running; dependencies are untouched.
- [Wipe fails midway, leaving the stack down] -> pre-flight before destroying, stop on first failure, and the result states the stack is down and which steps ran.
- [Build cache clear affects other projects] -> labelled machine-wide in the wizard and explainer, and gated by the typed name.
- [Large images make `up -d` slow after a pull] -> accepted; progress names the step.
- [Stopped stacks cannot be shown or restarted from the list] -> the wizard carries the files itself; remembering stopped stacks is phase 5.

## Open Questions

- Whether to stream the last line of pull and build output into the status line. Deferrable: it changes presentation only, not specs or tasks.
