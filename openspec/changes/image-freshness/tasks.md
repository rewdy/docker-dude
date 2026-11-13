# Tasks

## 1. Compose adapter: images, digests, environment

- [x] 1.1 Capture fixtures from real output (`compose images`, `image inspect`, `buildx imagetools inspect`, compose warnings for an unset variable) into `internal/compose/testdata`, with local paths replaced; verify no fixture contains a home path or credential
- [x] 1.2 Add `Stack` project directory and compose-file metadata (from the `com.docker.compose.project.working_dir` and `config_files` labels) and a helper that prefixes every command with `-p`, each `-f` and `--project-directory`; verify unit tests assert the exact argv, including paths with spaces
- [x] 1.3 Implement `ListImages` for a stack (service, reference, image ID, size, created, built flag) from `compose images` plus the existing built detection; verify against fixtures including a built service and a service with no image
- [x] 1.4 Implement local digest lookup (`RepoDigests`) and the container-image-label comparison that yields "recreate needed"; verify tests for pulled-not-recreated, current, and a missing image
- [x] 1.5 Implement the remote check wrapper around `buildx imagetools inspect` returning current / newer / unknown, comparing the index digest and the local platform digest; verify tests for each outcome plus not-found, unreachable host, auth failure and missing `buildx`
- [x] 1.6 Implement the environment check: parse compose's unset-variable warnings and reject resolved image references that are empty or start with `/`; verify against the captured warning fixture and a clean fixture
- [x] 1.7 Document the compose and buildx behaviours relied on (no re-pull of local tags, unset variables, stacks vanishing after removal) in `docs/architecture.md`; verify each statement matches a fixture or probe

## 2. Freshness engine

- [x] 2.1 Implement status derivation (pulled-not-recreated, newer available, built locally, current, unknown) with the documented priority; verify a table test over every combination of local and remote facts
- [x] 2.2 Implement the checker: concurrency cap of four, 15 s per-check timeout, deduplication by reference, ten-minute in-memory cache, re-check that clears the cache, and no command-log entries; verify tests with a fake executor and fake clock for each behaviour
- [x] 2.3 Implement age formatting and the caution threshold used only when the upstream answer is unknown; verify boundary tests at just under and over 60 days
- [x] 2.4 Add explainers for each status and for the images view in `internal/explain` (newer available, built locally, pulled-not-recreated, unknown, current, environment warning), each with the exact fix command; verify the existing coverage test is extended and fails if a status has no entry

## 3. Images view

- [x] 3.1 Build the images table (service, image, age, status, size) with width-responsive columns and a checking indicator for pending rows; verify golden output at 120, 80 and 50 columns
- [x] 3.2 Wire the images key to toggle the view, preserving stack and selection, with context hints and an empty state; verify model tests for toggling, selection kept, and no stack selected
- [x] 3.3 Feed checker results into the model without blocking input, and re-check on request; verify model tests with a fake checker for pending, resolved, unknown and re-check
- [x] 3.4 Show the unset-variable banner on the images view and the explainer `?` on each row; verify a model test renders the banner naming the variable and the explainer card for each status
- [x] 3.5 Update `docs/theme.md` and the README keymap for the images view; verify the theme-doc test still passes and the documented keys exist in the hint tests

## 4. Make fresh

- [x] 4.1 Implement plan construction (pull or build per service, optional `--no-cache`, `up -d --no-deps` only for running or paused services, whole-stack and single-service) as pure functions; verify argv tests for pulled, built, mixed, stopped-service and no-cache plans
- [x] 4.2 Add a runner path with a 30 minute timeout and sequential execution that stops at the first failure and reports completed and failed steps; verify tests with a fake executor for success, pull failure (no recreate), build failure, and context timeout
- [x] 4.3 Build the plan modal (exact commands, interruption and volumes-kept notes, no-cache toggle only when a build is present, single-key confirm); verify golden output and model tests for confirm, cancel and the toggle changing every build command
- [x] 4.4 Refuse to start when the environment check fails, naming the variable, and refuse one-off containers with the existing explanation; verify model tests that no state-changing command is run in either case
- [x] 4.5 Show per-step progress on the status line, log every command, refresh and re-check the affected services afterwards, and surface failures with the existing plain-English summary; verify model tests for progress text, log contents, post-refresh status "current", and a failed step
- [x] 4.6 Document make fresh in the README with the exact commands it runs; verify the documented commands match the plan tests

## 5. Fresh-start wizard

- [x] 5.1 Implement size gathering (images from `compose images`, volumes from `system df -v` by project label, build cache total) returning unknown on failure; verify against fixtures including a stack with no volumes and a failing `system df`
- [x] 5.2 Implement wizard plan construction (down with `-v` and `--rmi all` as ticked, `builder prune -f`, make-fresh plan, `up -d`) in the documented order, carrying the stack's files across the removal; verify argv tests for every option combination and that the start step reuses the captured files
- [x] 5.3 Build the wizard modal (checkboxes, live sizes, build-cache machine-wide warning, ordered preview with the removal dry-run, volumes option disabled when none exist); verify golden output and model tests for toggling, preview updates and the disabled option
- [x] 5.4 Implement the confirmation tiers (keypress for containers only, exact stack name otherwise) and the pre-flight that blocks every destructive step when start-again is ticked and the environment check fails; verify model tests for each tier, wrong name, and that a failing pre-flight removes nothing
- [x] 5.5 Execute the wizard plan stopping at the first failure, listing kept shared resources without treating them as failures, and reporting completed steps and that the stack is down when it fails midway or when start-again is unticked; verify model tests for success, midway failure, and kept images
- [x] 5.6 Add wizard explainers (each option, the build-cache scope, what the order means) and document the wizard in the README; verify the explainer coverage test and that the documented order matches the plan tests

## 6. Integration

- [x] 6.1 Add full-screen golden tests for the images view and wizard at 80x24 and 120x40, and extend the fit-every-state test to cover them at all supported sizes; verify no line exceeds the terminal and the background stays fully painted
- [x] 6.2 Run end-to-end against a throwaway stack with one pulled image deliberately pinned to an old tag and one built service: view statuses, make fresh for each, confirm recreation, then run the wizard with volumes and verify the volume is deleted only after the exact name is typed; verify with the opt-in E2E test and a pty drive, touching no other stack
- [x] 6.3 Confirm the real stack's unset-variable case is handled: start the app without `GITLAB_DEPENDENCY_PROXY`, verify the images view shows the warning and make fresh and the wizard refuse; verify by driving the binary against a throwaway stack with the same shape
