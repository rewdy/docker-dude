# Proposal

## Why

Docker Compose is hard to reason about from the CLI: stacks, containers, images and volumes are scattered across commands, and failures like stale cached images are invisible. `docker-dude` is a "docker for dummies" TUI that gives a Docker Desktop-style view of compose stacks and teaches the CLI as you use it. This change delivers the core shell; later phases build on it.

## What Changes

- New Go + Bubble Tea TUI that shells out to `docker compose` (`--format json` where available); no Docker SDK.
- Stack list: all compose stacks from `docker compose ls`, with status and config files.
- Containers table for the selected stack: service, container name, id, image, state, ports.
- Stack/container actions: `down`, `pause`/`unpause`, `restart`, and interactive shell (`exec`, TUI suspends and resumes).
- Command log pane: every action shows the exact `docker compose ...` command run.
- `?` plain-English explainer on any screen, item or action.
- Dry-run preview (`--dry-run`) before destructive actions, showing what will be affected.
- Tiered confirmations: none for restart, keypress for `down`, typed stack name for `-v` or image removal.

### Phase map

| Phase | Change | Scope |
|---|---|---|
| 1 | `tui-core` | **This change** |
| 2 | `image-freshness` | Age badge, "Make fresh" (pull vs `build --pull`), why-stale, fresh-start wizard, upstream digest check. Out of scope here. |
| 3 | `disk-volumes` | Disk view, per-stack volumes, safe prune with preview. Out of scope here. |
| 4 | `debugging` | Diagnose, live logs, port conflicts, open-in-browser. Out of scope here. |
| 5 | `stack-insight` | Doctor lints, effective config, stats sparklines, stopped-stack memory. Out of scope here. |

## Capabilities

### New Capabilities
- `stack-browser`: list compose stacks and their containers (name, id, image, state, ports).
- `stack-actions`: down, pause/unpause, restart and container shell, with dry-run preview and tiered confirmations.
- `command-transparency`: command log pane and `?` explainers that show and explain the underlying compose commands.

### Modified Capabilities

None.

## Impact

- New Go module (Go 1.24) with Bubble Tea; single-binary distribution.
- Runtime dependency on `docker` and `docker compose` (v2+) on `PATH`.
- No existing code or specs affected (greenfield repo).
- Visual layout is deferred to the design exercise (`design.md`).
