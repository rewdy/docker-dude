# Design

## Context

See `proposal.md` for motivation. The relevant current behavior:

- Modal layout uses `fitRows`/`fitRowsW` in `internal/ui/fitrows.go`, but plain `confirm` and `volumeConfirm` render their own rows; `Model.render` overlays a non-tall modal onto the pane area, which clips anything longer than the available rows.
- `volumeConfirm` caps its target list at ten entries and offers no way to inspect the rest. `planModal` and the fresh-start wizard shorten the command list through `fitRows`, dropping steps without an inspection path.
- `compose.RemoveVolumes` re-reads volume usage before each removal; if that re-read fails it sets `known = false` and still issues `docker volume rm`.
- Fresh-start sizes and the list of the stack's volumes both come from `docker system df -v`. If that command fails, the wizard sees no volumes and disables the option. `GatherWipeInfo` records a failed dry run in `WipeInfo.PreviewErr`, which the wizard displays but does not enforce.
- Wipe steps carry a captured `Stack`; the failure result card nonetheless tells the user to press `W`, which reads the current selection after the stack has left `docker compose ls`.

## Goals / Non-Goals

**Goals:**

- One consistent way to inspect a truncated target or command list while a confirmation is open.
- Confirmations whose warning and prompt cannot be clipped from the screen.
- Fail closed when Docker cannot answer a safety question: unknown usage skips a volume, a failed dry run blocks a wipe.
- Recovery text and actions that name the original stack rather than the current cursor.

**Non-Goals:**

- Reworking Bubble Tea's modal system or replacing `fitRows`.
- Adding Docker SDK access or new dependencies.
- Changing which CLI commands perform a deletion, or the existing confirmation tiers.
- Fixing the unrelated stack-browser, command-log, and post-refresh gaps found in the same audit.

## Decisions

**Extend the existing modal layout instead of introducing a new screen.** Add a small paging window to the modals that already have a long middle section (plain `confirm`, `volumeConfirm`, `planModal`, and the wizard's review step). The title, warning, and typed prompt stay in the head/tail rows that `fitRowsW` preserves; only the middle list is windowed, with a count of hidden entries. `up`/`down` move the window when the modal is not collecting typed input. Alternatives considered: a separate full-screen review page (more context switching and a new modal type), or simply raising the list caps (still fails on a small enough terminal).

**Inspectability, not a forced acknowledgement.** A hidden target can be revealed by paging, and the screen says how many are hidden. Confirmation remains available without forcing the user to page through every row. This meets the requirement that no target be applied that the user could not inspect, without adding a second gate on long lists. Alternative considered: disable confirmation until every row has been displayed; rejected as friction that would punish users with large volume sets on small terminals.

**Treat an unreadable usage re-check as unsafe.** `RemoveVolumes` will skip a volume whose usage cannot be re-read, with a reason naming the unknown usage, and continue with the remaining volumes. Docker's in-use refusal remains a skip with its own reason. Alternative considered: keeping the current behavior and relying on Docker to refuse; rejected because it makes a safety guarantee depend on a command that was already shown as un-runnable.

**Get volume names independently of volume sizes.** When `system df -v` fails, gather the stack's volume names from a label-filtered `docker volume ls` and leave the size unknown, so the Volumes option remains tickable. Alternative considered: reading volume definitions from `compose config`; rejected because Docker's compose project label is the owner signal already used throughout the app.

**Block confirmation on a failed wipe dry run.** The wizard keeps showing `PreviewErr` as a caution row, but `enter` on the options screen refuses to open confirmation and says the plan cannot be reviewed. No typed-acknowledgement escape hatch. Alternative considered: allowing the run with a warning; rejected because the ordered-preview requirement promises a dry-run result.

**Bind recovery to the captured stack.** The wipe result card uses the `Stack` already carried in the run state to print the exact `up -d` (or remaining step) command, and drops the `W` suggestion. Shared networks from the dry run are carried into the run state and listed in the result as kept with their reasons, alongside kept images.

## Risks / Trade-offs

- [Arrow keys now page a confirmation list] → Only handle them when the modal is not collecting typed input; typed prompts keep exclusive key ownership, as they do today.
- [Paging a list adds state to four modal types] → Share one tiny scroll helper and keep the modal types otherwise unchanged; cover with golden tests at 80x24, 120x40 and the existing smaller sizes.
- [Skipping on an unreadable usage re-check may skip an actually unused volume] → The reason is shown and the volume stays marked, so the user can retry deliberately.
- [The extra label-filtered volume listing adds a Docker call] → Only on the path where `df -v` already failed.
- [Golden files will change] → Regenerate only the goldens affected by intended visual changes. The known date-sensitive volume goldens must be fixed by pinning the test clock, not by regeneration.
- [Removing the `W` suggestion changes documented recovery text] → Update README and `docs/architecture.md` in the same change; the doc-consistency tests enforce this.

## Migration Plan

No data migration. Implementation lands in task groups with tests after each group; README and architecture notes are updated alongside the behavior they describe. Rollback is a normal git revert of the change's commits; no stored state or Docker-side effects depend on the new UI behavior.
