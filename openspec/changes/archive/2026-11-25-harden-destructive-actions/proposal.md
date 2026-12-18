# Proposal

## Why

The app can act on more than the user can see. Volume-deletion and `down` confirmations cap their target lists, make-fresh and fresh-start previews drop commands on short terminals, and Fresh Start still lets a plan run after its dry run failed. If a volume's usage cannot be re-read, deletion proceeds on the assumption that Docker will refuse an in-use volume. After a wipe fails partway, the result card advises pressing `W` to retry even though the stack has left `docker compose ls`, which can target the wrong stack. These are safety properties of a tool whose whole purpose is teaching destructive Docker commands.

## What Changes

- Every destructive preview makes all targets and all commands reviewable before confirmation, including on short terminals. Truncated lists gain a way to inspect the hidden entries; nothing is confirmed that has not been shown.
- Typed and keypress confirmations keep the prompt and the warning on screen at every supported size. Only the list between them shrinks, and an unreadable prompt cannot accept input.
- A failed `down --dry-run` blocks Fresh Start's confirmation instead of showing a caution row and letting the user proceed.
- When a volume's size cannot be read, Fresh Start still offers the volumes option and marks the size unknown. An unreadable usage re-check before deletion is treated as unsafe: the volume is skipped with a reason rather than deleted on assumption.
- A wipe that fails after `down` keeps recovery tied to the original stack's captured files and never suggests pressing `W` on whatever stack now sits under the cursor. Shared networks seen in the dry run are reported in the result card as kept, not omitted.
- Explain why a deletion was refused or skipped in the one-line status area, leading with the outcome.

Out of scope: missing stack-browser columns, command-log clipping, post-refresh upstream checks, phases 4 and 5 of the roadmap, and syncing the `volumes-view` delta specs into `openspec/specs/`.

## Capabilities

### New Capabilities

- `destructive-action-safety`: cross-cutting guarantees that volume deletion, `down`, make fresh and fresh start show everything they will act on, keep confirmations visible, re-check usage conservatively, and bind recovery to the original stack.

### Modified Capabilities

- `stack-actions`: `down` previews and typed confirmations must expose every target and keep the prompt usable on small terminals.
- `fresh-start`: a failed dry run blocks confirmation; unreadable sizes keep the volumes option usable; failure recovery stays bound to the original stack; shared networks from the dry run appear in the result card.
- `image-refresh`: the make-fresh plan must be fully reviewable before the user can confirm it.

## Impact

- `internal/ui`: confirmation rendering and keyboard handling, wizard and plan previews, volume target resolution and result cards, the fresh-start result card and its recovery notice, and the fit helpers that budget modal rows.
- `internal/compose`: volume removal's usage re-check, fresh-start size gathering and preview, and the retained stack files used after a failed step.
- Documentation: README safety claims and `docs/architecture.md` safety notes. Existing tests assert that documentation matches the code, so they move with the behavior.
- Tests: unit tests for conservative re-checks and stack-bound recovery, plus golden and fit tests at the supported terminal sizes. No new Go dependencies.
