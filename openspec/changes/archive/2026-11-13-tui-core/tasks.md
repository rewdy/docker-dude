# Tasks

## 1. Project setup

- [x] 1.1 Init Go module (Go 1.24) with Bubble Tea, Lip Gloss and Bubbles; verify `go build ./...` succeeds and a stub `main` launches and quits on `q`
- [x] 1.2 Add `.gitignore` (via ve-gitignore), `Makefile` with `build`, `test`, `lint`; verify `make build test` passes

## 2. Docker/compose adapter

- [x] 2.1 Implement a command runner that executes `docker`/`docker compose`, captures stdout/stderr/exit code/duration, and exposes the exact command line; verify with unit tests using a fake executor
- [x] 2.2 Implement preflight checks (docker CLI present, daemon reachable, compose version supported) returning plain-English errors; verify unit tests cover each failure and a manual run with Docker stopped shows the message
- [x] 2.3 Parse `docker compose ls --format json` into stacks; verify against fixture JSON, including zero stacks
- [x] 2.4 Parse `docker compose -p <name> ps -a --format json` into containers (service, name, id, image, state, ports, built vs pulled); verify against fixtures including a `run` container and a built service
- [x] 2.5 Implement actions: restart, pause/unpause, down (with `--dry-run` preview parsing), down with volumes, and exec; verify unit tests assert the exact argv for each

## 3. Theme and chrome

- [x] 3.1 Define palette (blue/cyan/green/mint/dim/amber/red) and blue-to-green gradient helper with 256/16-colour fallback; verify unit tests for gradient endpoints and fallback mapping
- [x] 3.2 Render the banner with gradient, slant fill, and one-line collapse below the minimum width; verify golden-output tests at wide and narrow widths
- [x] 3.3 Implement texture helpers (slant, dots, check) with ASCII fallback; verify golden-output tests for both glyph sets
- [x] 3.4 Document the theme (palette, textures, fallbacks) in `docs/theme.md`; verify the file matches the implemented values

## 4. Stack browser (stack-browser spec)

- [x] 4.1 Build the stacks pane: list, selection, empty-state dots, running count; verify model tests for navigation and empty state
- [x] 4.2 Build the containers table with columns responsive to width (container id hidden first); verify model tests at several widths
- [x] 4.3 Add periodic refresh plus refresh-after-action, without logging routine polls; verify tests with a fake clock and fake adapter
- [x] 4.4 Show the preflight error screen when Docker is unavailable; verify model test renders the plain-English message

## 5. Command log and explainers (command-transparency spec)

- [x] 5.1 Build the command log pane (command, outcome, duration; polling excluded); verify model tests for ordering and failure styling
- [x] 5.2 Build the context-sensitive key hint bar; verify tests that hints change with pane focus and when a prompt is open
- [x] 5.3 Write explainer content for stacks, containers, states and each action (including down vs down with volumes) in `internal/explain`; verify a test that every action and state has an explainer
- [x] 5.4 Build the `?` overlay (open, toggle, escape); verify model tests for open/dismiss and focus restoration

## 6. Actions and confirmations (stack-actions spec)

- [x] 6.1 Wire restart and pause/unpause for stack and container selection, running async with an in-progress indicator; verify model tests that the UI stays responsive and results reach the log
- [x] 6.2 Implement the down flow: dry-run preview modal, single-key confirm, cancel; verify model tests for confirm, cancel and "volumes kept" text
- [x] 6.3 Implement the typed-name confirmation for volume/image deletion, in red style; verify tests for exact match, wrong name and cancel
- [x] 6.4 Implement shell via Bubble Tea exec hand-off, with a clear message for non-running or shell-less containers; verify model tests for the error paths and a manual run that returns to the same selection after exit
- [x] 6.5 Show failed actions with error output and plain-English summary; verify a test with a fake non-zero exit

## 7. Integration

- [x] 7.1 Compose the full screen layout (banner, panes, log, hint bar) and handle resize; verify golden-output tests at 80x24 and 120x40
- [x] 7.2 Run end-to-end against a throwaway compose stack (up, browse, restart, pause, down preview, shell, down) and verify every spec scenario by hand
- [x] 7.3 Write `README.md` (install, usage, keymap, requirements); verify the documented build and run commands work as written
