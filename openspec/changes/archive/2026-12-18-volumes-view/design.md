# Design

## Context

Builds on the archived `tui-core` and `image-freshness` changes: the `runner.Executor`, the view-mode toggle, the modal system (`confirm`, `infoModal`, `explainerOver`, `fitRows`), the typed-name tiers, and `compose.ParseSize` / `Size.Human`. See proposal.md for motivation.

Observed on a real machine while designing (read-only, plus throwaway volumes):

- 16 volumes, 3.483 GB; 15 unused, 7 anonymous (64-hex names). `docker volume ls -f dangling=true` and `Links=0` in `df -v` agree.
- `docker system df -v --format json` is the only source of per-volume **size** and **link count** (0.6 s here). `docker volume ls` has no size. Its JSON carries Name, Driver, Labels, Links, Size (as text, e.g. `65.96MB`) and Mountpoint but **no creation date**.
- `docker volume inspect <all names>` returns `CreatedAt` for every volume in one call (30 ms).
- The compose project label is the only owner signal. Two big volumes (`vscode` 737 MB, `fabric3-workspace` 1.9 GB) have no labels, options or driver hints: nothing says who made them.
- The host cannot read a volume's files (Docker Desktop keeps them in a VM; the mountpoint is not on the host). Listing contents needs a container.
- `docker run --rm -v NAME:/v:ro busybox ...` lists and sizes a 718 MB volume in 0.14 s, and a read-only mount is accepted while another container uses the volume.
- `docker volume rm` refuses a volume referenced by any container, running or stopped, with `volume is in use`. With several names it **continues past a failure**, prints each removed name on stdout, prints the failure on stderr, and exits 1.
- `docker volume prune` removes every unused volume; the set can change between a preview and the run.

## Goals / Non-Goals

**Goals:**
- Make it obvious what each volume is, who uses it, how big it is, and whether it is safe to delete.
- Let a user identify an unlabelled volume without leaving the app.
- Delete one or many volumes with confirmation proportional to the data at risk, never touching one in use.

**Non-Goals:**
- Backup, restore, create, rename or edit volumes.
- Bind mounts and non-`local` drivers.
- Live size updates (sizes refresh with the normal poll, not continuously).

## Decisions

### One machine-wide list, not per stack
The volumes view lists every volume. Unlabelled and anonymous volumes belong to no stack, and they are exactly the ones users want to find. The selected stack's volumes are marked rather than being the only ones shown. A filter narrows to one stack.
- Alternative: show only the selected stack's volumes. Rejected: it hides the 9 volumes here that have no owner.

### Data sources
One `docker system df -v --format json` per refresh gives name, size, link count and labels. One `docker volume inspect` over all names gives `CreatedAt`. Both are read-only. Owner is the `com.docker.compose.project` label. The existing `ParseVolumeSizes` filters by project and is generalised to return every volume.
- Usage is **Links > 0** from `df -v`. It counts stopped containers, matching what `volume rm` enforces.
- "Stack is down" means the owner project has no containers. It is derived from the stack list the app already polls, so it costs no extra call.
- Alternative: `docker ps -a --filter volume=NAME` per volume. Rejected: one call per volume, and `Links` already answers the question.

### Polling and cost
The view refreshes with the existing 3 s poll only while open, and `df -v` is skipped when the view is closed. Sizes that cannot be parsed show as unknown. If `df -v` fails, the list falls back to `docker volume ls` (names, labels, no sizes) and every size reads unknown, so the view still works.

### Peek runs a throwaway read-only container
`docker run --rm --network none -v NAME:/v:ro HELPER sh -c 'cd /v && du -ak -d1 . | sort -rn | head -N'` with a 20 s timeout. `HELPER` is the first of `busybox:latest`, `alpine:latest`, `alpine:3` that exists locally; the app never pulls. `--network none` and `:ro` mean it can neither change the volume nor reach out. `--rm` plus a unique `--name` lets a timed-out helper be removed by name afterwards, so none is left behind. Output is parsed into rows (entry, size) shown largest first in a scrolling card, and the command is logged.
- Alternative: copy files out with `docker cp`. Rejected: needs a container anyway and moves data.
- Alternative: browse the host mountpoint. Rejected: not readable on Docker Desktop.

### Delete one at a time, never prune
Each volume is removed with `docker volume rm NAME`, sequentially, so every command is logged and a failure is attributed to its volume. `volume prune` is not used: its target set can differ from what the user saw. Before running, usage is re-read; a volume that gained a container is skipped and named. A refusal from Docker (`volume is in use`) is reported as skipped with Docker's text, not as an error. Space freed is the sum of the sizes of volumes actually removed.
- Alternative: one `docker volume rm a b c`. Observed to continue past a failure, but stdout/stderr attribution is by parsing text, and each command is no longer separately logged.

### Marking
A set of marked names lives in the model, independent of the filter, so changing the filter does not lose marks. Only unused volumes can be marked. Marks that a filter hides are kept but excluded from the delete target and from the confirmation, and the status line says how many are hidden.

### Confirmation tiers
Reusing the existing modal styling:

| Situation | Confirmation |
|---|---|
| every volume to delete is 0B | one keypress |
| one volume holding data (or unknown size) | its exact name |
| several volumes, any holding data | the count, e.g. `5`, in the destructive style |

An unknown size counts as data. A volume whose owner stack is down gets a named warning in the card. The count (not the names) is typed for bulk because typing five names is not realistic; the card lists every volume and the total so the number is meaningful.

### Filters, sort, totals
Filters cycle all, unused, anonymous, then each owning stack. Sort cycles size, age, name. Defaults: all, size descending. Totals show listed and listed-unused sizes, which answers "how much can I reclaim" at a glance.

### Keys
`v` toggles the view, `space` marks, `a` marks all unused, `x` clears marks, `f` cycles filters, `o` cycles sort, `p` peeks, `d` deletes. The images view's `f` (make fresh) is unaffected because the volumes view has its own key map. Keys are advertised in the hint bar and tested against the README as before.

### Package layout
`internal/compose/volumes.go` (listing, usage, owner, age), `peek.go`, `volrm.go`; `internal/ui/volumesview.go`, `volumedelete.go`, `peekcard.go`. Each sits behind an interface so the model is tested with fakes, as in earlier phases.

## Risks / Trade-offs

- [Deleting data cannot be undone] -> tiered typed confirmation, in-use re-check, a named warning for a stopped stack's volume, and no prune. No backup, by decision.
- [An unlabelled volume looks like junk but holds something] -> peek shows contents first; the explainer says to peek before deleting.
- [`df -v` is slow on machines with very many volumes] -> only runs while the view is open; falls back to names without sizes if it fails or exceeds its timeout.
- [Peek needs a helper image] -> uses one that is already local; says clearly when none is.
- [A volume becomes used between marking and deleting] -> re-check immediately before; also Docker itself refuses.
- [Bulk count confirmation is weaker than a name] -> the card lists every volume and the total; only available when more than one is selected.
- [Sizes can be stale by up to one poll] -> shown as of the last refresh; re-read right before the confirmation card.

## Open Questions

- Whether to show a volume's mount destinations (which container path uses it). Deferrable: it adds a column, not behaviour.
