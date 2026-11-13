# Tasks

## 1. Compose adapter: listing, usage, peek, removal

- [x] 1.1 Capture fixtures from real output (`system df -v`, `volume inspect` for several volumes, `volume rm` with one in use, peek `du` output, a failing peek) into `internal/compose/testdata`, naming other projects generically; verify no fixture contains a home path or a real stack name
- [x] 1.2 Generalise volume parsing to return every volume with name, size, link count and project label from `df -v`, and merge `CreatedAt` from one `volume inspect` over all names; verify against fixtures including anonymous, unlabelled, empty and in-use volumes, and that a missing `CreatedAt` leaves age unknown
- [x] 1.3 Derive owner, anonymous flag, usage (links > 0) and stack-down status from the volume list plus the stack list; verify a table test over every combination, including an owner project that has no containers
- [x] 1.4 Implement the list reader with fallback to `docker volume ls` (no sizes) when `df -v` fails or times out; verify tests for success, `df -v` failure with sizes unknown, and total failure returning an error
- [x] 1.5 Implement peek: choose the first local helper image from `busybox:latest`, `alpine:latest`, `alpine:3` without pulling, run the read-only, no-network `du` listing under a 20 s timeout, parse rows largest first, and remove a timed-out helper by name; verify argv tests (`:ro`, `--network none`, `--rm`, unique name) and parse tests for empty, many and malformed output
- [x] 1.6 Implement removal: re-read usage immediately before, remove each volume with `docker volume rm NAME` sequentially, classify results as removed, skipped (in use, with Docker's reason) or failed, and sum the sizes of volumes actually removed; verify with a fake executor for success, volume that became used, Docker refusing, and a missing volume
- [x] 1.7 Document the Docker behaviours relied on (`df -v` as the only size source, no `CreatedAt` in `volume ls`, stopped containers count as users, `volume rm` continuing past a failure, host cannot read volumes, prune's moving target) in `docs/architecture.md`; verify each statement matches a fixture or probe, extending the existing doc-to-fixture test

## 2. Volumes table

- [x] 2.1 Build the volumes table (name, owner, status, size, age, mark column) with width-responsive columns that never truncate STATUS, anonymous names shortened, and the selected stack's volumes marked; verify golden output at 120, 80 and 50 columns
- [x] 2.2 Implement filters (all, unused, anonymous, per stack), sort (size, age, name), defaults and totals for listed and listed-unused; verify model tests for each filter and sort, totals following the filter, and selection kept by name across a re-sort and refresh
- [x] 2.3 Wire the `v` key to toggle the view, restoring the previous view, stack and selection, with the poll running only while it is open; verify model tests for toggling, no `df -v` call while closed, and the empty state
- [x] 2.4 Add volume explainers (each status, unlabelled, anonymous, stack-down, filters, peek, deletion) with exact commands, and extend the explainer coverage test; verify the test fails if a status has no entry
- [x] 2.5 Update the README keymap and `docs/theme.md` for the view; verify the existing README-keys-match-hints test passes with the new keys

## 3. Peek

- [x] 3.1 Build the peek card: entries largest first, total, the command shown, scrolling with a marker for long listings, and the empty and no-helper states; verify golden output and model tests for scrolling to the last entry, empty, and no helper image
- [x] 3.2 Run peek off the UI goroutine with a progress line, log the command, and show the plain-English reason plus raw output on failure or timeout; verify model tests that the UI stays responsive, the command is logged, and a failed helper leaves no entry behind
- [x] 3.3 Allow peek on a volume in use (read-only mount) and confirm the card says nothing was changed; verify a model test with an in-use volume

## 4. Marking and deleting

- [x] 4.1 Implement marks (toggle, mark all unused, clear), refusing volumes in use with a message naming what uses them, keeping marks across filter changes, and excluding hidden marks from the target; verify model tests for each, including a marked volume hidden by a filter
- [x] 4.2 Build delete-target resolution (marked set, else the selected volume) and the confirmation card listing volumes, sizes, total and a stopped-stack warning; verify golden output and model tests for single, marked, in-use selected, and unknown-size cases
- [x] 4.3 Implement the three confirmation tiers (keypress for all-empty, exact name for one volume with data, the count for several with data), with unknown size counting as data and the destructive style; verify tests for each tier, wrong and partial answers, cancel keeping marks, and that `y` is typed rather than confirming in a typed prompt
- [x] 4.4 Execute the deletion sequentially off the UI goroutine, re-checking usage first, continuing past skips, logging every command, and building the result card (removed, skipped with reasons, failed, space freed); verify model tests for all-success, partial skip, volume that became used, and Docker refusing
- [x] 4.5 Clear marks for deleted volumes only, refresh the list afterwards, block other actions while a deletion runs, and keep prune out entirely; verify model tests for the marks left behind and a test asserting no argv contains `prune`
- [x] 4.6 Document volume viewing and deletion in the README with the exact commands, tied to the code by test as the existing docs are; verify the documented commands match the argv tests

## 5. Integration

- [ ] 5.1 Add full-screen golden tests for the volumes list, filtered list, peek, each confirmation tier and the result card at 80x24 and 120x40, and extend the fit-every-state test to them at all supported sizes; verify no line exceeds the terminal and the background stays fully painted
- [ ] 5.2 Run end to end against throwaway volumes (empty, with data, in use by a container, anonymous, one owned by a stack that is down): view, filter, peek, mark, delete with each tier and wrong answers, and bulk delete with one in use; verify with the opt-in E2E test and a pty drive, touching no other volume
- [ ] 5.3 Confirm against the real machine read-only that the list matches `docker volume ls` and `df -v` (names, sizes, in-use counts) and that nothing is deleted; verify by driving the binary and comparing, then pressing no delete key
