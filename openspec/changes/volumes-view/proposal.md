# Proposal

## Why

Volumes are where a stack's data lives, and they are the one Docker resource docker-dude shows nothing about. On a real machine, 16 volumes hold 3.5 GB; 15 of them are unused and 7 have 64-character anonymous names that say nothing about who made them. Two (`vscode`, `fabric3-workspace`, 2.6 GB between them) carry no label at all, so neither their owner nor their contents can be told from `docker volume ls`. A stale database volume is also the reason a "fresh" container still behaves old. Users need to see what each volume is, who uses it, how big it is, and to delete the stale ones safely. This is phase 3 of docker-dude and builds on the images view and fresh-start wizard.

## What Changes

- A **volumes view**, toggled like the images view, listing every volume on the machine (not only the selected stack's): name, owning stack, in-use status, size and age.
- **Usage detection** from Docker's own link count and container filter, shown as in use, unused, or unused but belonging to a stack that is down.
- **Filters and sort**: all, unused, anonymous, or one stack; sort by size, age or name.
- **Peek**: list a volume's top-level files and sizes through a short-lived, read-only helper container, so an unlabelled volume can be identified before deletion.
- **Delete**: one volume, or several marked at once, with the size to be freed shown first. Volumes in use are never offered for deletion.
- **Tiered confirmation**: one keypress for empty volumes; the volume's exact name for one that holds data; the number of volumes for a bulk delete that includes data. A volume belonging to a stack that is down gets an extra warning.
- A **result card** for bulk deletes listing what was removed and what was skipped or failed, and why.
- Explainers for each volume state, the filters, peek, and what deletion does.

Out of scope: backing a volume up or restoring it, creating volumes, editing a volume's contents, bind mounts (they are host directories, not Docker volumes), and volume drivers other than `local`.

## Capabilities

### New Capabilities
- `volumes-view`: the volumes list with owner, usage, size and age; filters and sort; peek at contents.
- `volumes-delete`: single and bulk deletion, in-use protection, tiered confirmation, and the result card.

### Modified Capabilities

None. The existing `fresh-start` capability already deletes a stack's volumes as part of a wipe; that behaviour is unchanged.

## Impact

- `internal/compose`: volume listing, usage and ownership, peek, removal.
- `internal/ui`: volumes table, filter and mark state, peek card, delete confirmations.
- `internal/explain`: volume explainers (the existing coverage test extends to them).
- The size parsing and typed-name confirmation introduced for the fresh-start wizard are reused.
- Runtime: a helper image (`busybox` or `alpine`) must already exist locally for peek; the app never pulls one. Without it, peek is unavailable and says so.
- No new Go dependencies.
