# Proposal

## Why

Compose never re-pulls a tag that already exists locally, and `build` reuses cached base layers, so services silently run old images. Observed on a real stack: `swagger-ui:latest` was 70 days old and `nginx:alpine` 71 days, with nothing in the UI or CLI saying so. Users can't see the problem or fix it without knowing the right commands. This is phase 2 of docker-dude and builds on `tui-core`.

## What Changes

- Images view for the selected stack: service, image, age, freshness status, size.
- Best-effort upstream check comparing the local image digest with the registry's (via `docker buildx imagetools inspect`). Falls back to age only when the registry can't be reached.
- Detection of containers still running an older image than the one now tagged locally ("pulled but not recreated").
- "Make fresh" action: per service, pulls (image services) or `build --pull` (built services), optionally `--no-cache`, then recreates the container without touching its dependencies.
- Environment check before any pull, build or recreate: refuse when the compose files reference unset variables (the stack would render blank image names).
- Plain-English "why is this stale" explainers, each with the exact fix command.
- Fresh-start wizard: tick what to wipe (containers, images, volumes, build cache), see sizes, preview the ordered steps, confirm, then run down, remove, pull-or-build, up.

Out of scope: disk and volume management beyond the wizard (phase 3), debugging aids (phase 4), stack insight (phase 5), registry credential handling, scheduled or automatic refresh, staleness of a built image's base image.

## Capabilities

### New Capabilities
- `image-freshness`: images view, age and upstream badges, recreate-needed detection, stale-reason explainers, environment warning.
- `image-refresh`: the "Make fresh" action with pull vs build selection, recreate, environment check, progress and failure handling.
- `fresh-start`: the guided wipe-and-rebuild wizard with sizes, ordered preview and tiered confirmation.

### Modified Capabilities

None. `tui-core` is not yet archived, so there are no main specs to modify; the explainer, hint and log behaviours it defines are reused as-is.

## Impact

- `internal/compose`: images listing, local and remote digests, refresh and wipe command construction, environment check.
- `internal/ui`: images view, make-fresh flow, wizard modal.
- `internal/explain`: new stale-reason and wizard explainers (the existing coverage test extends to them).
- Runtime: `docker buildx` is optional; without it the upstream badge degrades to age only.
- Network: manifest requests to registries while the images view is open. No new Go dependencies.
- Should be archived after `tui-core`.
