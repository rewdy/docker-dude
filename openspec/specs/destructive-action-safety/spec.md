# destructive-action-safety Specification

## Purpose

Keeps destructive flows honest when the screen is small or Docker cannot answer: users must be able to see everything a confirmation will act on, prompts must stay visible, and recovery must stay tied to the stack that was actually changed.

## Requirements

### Requirement: Everything acted on is reviewable

The system SHALL let the user inspect every target and every command a destructive confirmation will apply before the confirmation is accepted, regardless of terminal size or list length. No target or command SHALL be applied that the user could not inspect.

#### Scenario: Long target list
- **WHEN** the targets of a deletion exceed the room available in the confirmation
- **THEN** the system provides a way to inspect the remaining targets before confirming
- **AND** shows how many targets are not currently visible

#### Scenario: Long command plan
- **WHEN** a plan's commands do not all fit on the screen
- **THEN** the user can move through the whole plan before confirming it

#### Scenario: Failed dry run
- **WHEN** a dry run needed for a destructive preview fails
- **THEN** the system does not offer a confirmation for that plan
- **AND** explains why the plan cannot be reviewed

### Requirement: Confirmation prompts stay visible

The system SHALL keep the warning and the keypress or typed prompt on screen at every supported terminal size, shrinking only the informational list between them. Confirmation input SHALL be unavailable when the prompt is not visible.

#### Scenario: Short terminal
- **WHEN** a confirmation is shown on a short terminal
- **THEN** the warning and the prompt remain on screen
- **AND** the list of targets or commands is shortened with an indication of what is hidden

#### Scenario: Prompt cannot fit
- **WHEN** the prompt cannot be displayed at all
- **THEN** the system does not accept confirmation input for that screen

### Requirement: Conservative usage re-check

The system SHALL re-read a volume's usage immediately before deleting it. If usage cannot be determined, the system SHALL treat the volume as unsafe to delete and skip it with a reason rather than assuming Docker will refuse an in-use volume.

#### Scenario: Usage re-read fails
- **WHEN** the usage re-read fails or times out before deletion
- **THEN** that volume is skipped with a reason that says its usage is unknown
- **AND** the other volumes in the plan are still processed

#### Scenario: Volume became used
- **WHEN** a volume marked earlier gained a container before deletion
- **THEN** it is skipped and named in the result

#### Scenario: Docker refuses
- **WHEN** Docker refuses to remove a volume because it is in use
- **THEN** that volume is reported as skipped with Docker's reason, not as a failure of the whole action

### Requirement: Recovery stays bound to the original stack

The system SHALL keep recovery guidance and recovery actions bound to the stack whose files were captured before a destructive run. It SHALL NOT offer an action that would apply to a different stack merely because that stack is now selected.

#### Scenario: Stack left the stack list
- **WHEN** a wipe fails after removing containers and the stack no longer appears in the stack list
- **THEN** the result explains that the stack is down and shows the exact command to finish or restart it using the captured files
- **AND** does not direct the user to a key that would start a wizard on the currently selected stack

#### Scenario: Selection changed after failure
- **WHEN** the user selects another stack after such a failure
- **THEN** no recovery action targets the newly selected stack

### Requirement: Kept shared resources appear in the result

The system SHALL carry any resource that a dry run reported as left alone because another project uses it into the result of the destructive run, with the reason, and SHALL NOT treat it as a failure.

#### Scenario: Shared network
- **WHEN** the dry run reports a network still in use outside the stack
- **THEN** the result lists that network as kept with the reason
