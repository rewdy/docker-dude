# Tasks

## 1. Reviewable confirmations

- [x] 1.1 Add a shared paging helper that keeps head and tail rows fixed while a middle list is windowed, with a hidden-entry count, and verify it with unit tests covering first page, last page and a list that fits
- [x] 1.2 Wire paging into the plain down confirmation and the volume confirmation without letting navigation keys act on the stack behind an open modal; verify with model tests that up/down move the window and typed-name input still works
- [x] 1.3 Replace the fixed ten-volume cap in the volume confirmation with the paged list and hidden count; verify golden and fit tests at 80x24, 120x40 and the smaller supported sizes that the warning and typed prompt stay on screen and every target is reachable
- [x] 1.4 Wire paging into the make-fresh plan and fresh-start review screens; verify golden and fit tests that every command is reachable before confirmation and the hidden count is shown

## 2. Conservative volume deletion

- [x] 2.1 Skip a volume whose usage re-read fails or times out, with a reason naming the unknown usage, while continuing with the other targets; verify with a fake-executor test alongside the existing became-used and Docker-refusal tests
- [x] 2.2 Keep a skipped volume marked and list it with its reason in the result card; verify with a model test that only removed volumes are unmarked
- [x] 2.3 Update the README volume-deletion section and the safety notes in `docs/architecture.md` to match the new skip rule; verify the existing README-and-code consistency tests pass

## 3. Fresh start plan safety

- [x] 3.1 Gather the stack's volume names from a label-filtered volume listing when `docker system df -v` fails, leaving sizes unknown; verify with a fake-executor test that the fallback is used only after the `df -v` failure
- [x] 3.2 Keep the volumes option tickable and labelled unknown when neither sizes nor names can be read; verify with a wizard test asserting the option state and displayed text
- [x] 3.3 Refuse to open the fresh-start confirmation when the dry run failed, naming the failure in the notice, while keeping the normal confirmation path; verify with model tests for both cases
- [x] 3.4 Carry shared networks reported by the dry run into the run state and list them as kept with their reasons in the result card; verify with a test that they are neither failed steps nor omitted
- [x] 3.5 Update the README fresh-start table and `docs/architecture.md` notes for the dry-run gate, unknown sizes and kept networks; verify the existing doc-consistency tests pass

## 4. Stack-bound recovery

- [x] 4.1 Replace the "press W to try again" result text with the exact command for the captured stack, using the same compose arguments as the run; verify with a test that the text names the original stack
- [x] 4.2 Ensure no recovery action targets the stack currently under the cursor after a failed wipe; verify with a model test that changes the selection before invoking recovery and asserts the captured stack is still the target
- [x] 4.3 Update the README fresh-start failure wording to match the result card; verify the existing doc-consistency tests pass

## 5. Integration and verification

- [x] 5.1 Pin the volume table clock in `volHarness` to the existing `volNow` fixture date so generated ages are stable; verify `make test` passes without regenerating the date-sensitive goldens
- [x] 5.2 Add full-screen goldens and fit checks for every destructive confirmation at 80x24 and 120x40 plus the smaller supported sizes; verify no prompt is clipped and no target count is unreachable
- [x] 5.3 Run `make test`, `make lint` and `openspec validate harden-destructive-actions --strict`; verify all three pass
