# volumes-delete Specification

## Purpose

Lets the user delete stale volumes, one or many, with protection for volumes in use and confirmation that grows with how much data would be lost.

## Requirements

### Requirement: Mark volumes
The system SHALL let the user mark and unmark volumes in the list, and mark all listed unused volumes at once, showing how many are marked and their combined size.

#### Scenario: Mark one
- **WHEN** the user presses the mark key on a volume
- **THEN** it is shown as marked and the marked count and total size update

#### Scenario: Unmark
- **WHEN** the user presses the mark key on a marked volume
- **THEN** it is unmarked

#### Scenario: Mark all unused
- **WHEN** the user presses the mark-all key
- **THEN** every listed unused volume is marked and no volume in use is

#### Scenario: Volumes in use cannot be marked
- **WHEN** the user tries to mark a volume that is in use
- **THEN** it is not marked and the status line explains that it is in use and by what

#### Scenario: Clear
- **WHEN** the user clears the marks
- **THEN** no volume is marked

### Requirement: Delete target
The system SHALL delete the marked volumes when any are marked, otherwise the selected volume, and SHALL show exactly which volumes and how much space before asking for confirmation.

#### Scenario: Delete the selected volume
- **WHEN** nothing is marked and the user presses delete on an unused volume
- **THEN** a confirmation names that volume, its size and its owner

#### Scenario: Delete the marked volumes
- **WHEN** volumes are marked and the user presses delete
- **THEN** a confirmation lists them with their sizes and the total

#### Scenario: Selected volume in use
- **WHEN** the user presses delete on a volume in use and nothing is marked
- **THEN** nothing is deleted and the system explains what is using it

### Requirement: In-use protection
The system SHALL never offer a volume that is in use for deletion, and SHALL re-check usage immediately before deleting, so a volume that became used after it was marked is skipped.

#### Scenario: Became used after marking
- **WHEN** a marked volume gains a container before the user confirms
- **THEN** it is left out of the deletion and named as skipped, and the rest proceed

#### Scenario: Docker refuses
- **WHEN** Docker refuses to delete a volume because it is in use
- **THEN** that volume is reported as skipped with Docker's reason, not as a failure of the whole action

### Requirement: Tiered confirmation
The system SHALL scale confirmation to the data at risk: one keypress when every volume to delete is empty; the exact volume name when a single volume holds data; the number of volumes when several are deleted and any holds data, shown in the destructive style.

#### Scenario: Empty volumes only
- **WHEN** every volume to delete reports 0B
- **THEN** one keypress confirms

#### Scenario: One volume with data
- **WHEN** a single volume holding data is to be deleted
- **THEN** it is deleted only after its exact name is typed

#### Scenario: Several volumes, some with data
- **WHEN** several volumes are to be deleted and at least one holds data
- **THEN** they are deleted only after the number of volumes is typed

#### Scenario: Wrong answer
- **WHEN** the typed text does not match
- **THEN** nothing is deleted and the prompt says so

#### Scenario: Unknown size counts as data
- **WHEN** a volume's size is unknown
- **THEN** it is treated as holding data for the purpose of confirmation

#### Scenario: Cancel
- **WHEN** the user cancels at any point
- **THEN** nothing is deleted and the marks are kept

### Requirement: Stopped stack warning
The system SHALL warn, in the confirmation, when a volume to be deleted belongs to a stack that is down, and name the stack.

#### Scenario: Volume of a down stack
- **WHEN** a volume to delete is unused and its owner stack has no containers
- **THEN** the confirmation says the stack's data will be lost and starting it again will begin empty

### Requirement: Execution and result
The system SHALL delete the volumes without freezing the interface, continue past a volume that cannot be deleted, log every command, and report which volumes were removed, skipped and failed with the space freed.

#### Scenario: All succeed
- **WHEN** every volume is deleted
- **THEN** a result card lists them and the space freed, and the list refreshes without them

#### Scenario: Some skipped
- **WHEN** some volumes could not be deleted
- **THEN** the card lists those separately with each reason, and the rest are still deleted

#### Scenario: Marks after deleting
- **WHEN** the action finishes
- **THEN** deleted volumes are no longer marked and skipped ones stay marked

#### Scenario: Space freed is measured, not assumed
- **WHEN** the card reports space freed
- **THEN** it is the sum of the sizes of the volumes actually removed, not of those requested

### Requirement: No prune
The system SHALL delete only the volumes it has shown the user, and SHALL NOT use a command that deletes every unused volume, because that set can change between preview and execution.

#### Scenario: Volume created after the preview
- **WHEN** a new unused volume appears after the user saw the list
- **THEN** it is not deleted
