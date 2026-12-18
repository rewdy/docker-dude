# Spec Delta

## MODIFIED Requirements

### Requirement: Down with preview

The system SHALL show a dry-run preview of what `down` will remove before running it, then require a single keypress confirmation. The user SHALL be able to inspect every target in the preview before confirming, and the system SHALL NOT offer a confirmation when the dry run failed.

#### Scenario: Preview shown
- **WHEN** the user presses the down key on a stack
- **THEN** the system shows the containers and networks that would be removed, obtained from a dry run
- **AND** states that volumes are kept

#### Scenario: Confirm
- **WHEN** the user confirms the preview
- **THEN** the stack is brought down and the command log records the result

#### Scenario: Cancel
- **WHEN** the user cancels the preview
- **THEN** nothing is changed

#### Scenario: Preview longer than the screen
- **WHEN** the preview contains more targets than fit on the screen
- **THEN** the user can inspect all of them before confirming
- **AND** the number of hidden targets is shown

#### Scenario: Dry run fails
- **WHEN** the dry run fails
- **THEN** no confirmation is offered
- **AND** the failure is explained and nothing is changed

### Requirement: Destructive actions require typed confirmation

The system SHALL require the user to type the stack name before running any action that deletes volumes or images. The warning and the typed prompt SHALL stay visible at every supported terminal size, and an action SHALL not run when the prompt is not visible.

#### Scenario: Down with volumes
- **WHEN** the user requests down with volume removal
- **THEN** the system shows the dry-run preview including the volumes to be deleted, in the destructive (red) style
- **AND** proceeds only after the user types the exact stack name

#### Scenario: Wrong name
- **WHEN** the typed text does not match the stack name
- **THEN** the action does not run

#### Scenario: Short terminal
- **WHEN** the confirmation is shown on a short terminal
- **THEN** the warning and the typed prompt remain on screen
- **AND** the target list is shortened with an indication of what is hidden
