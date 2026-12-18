# stack-actions Specification

## Purpose

Lets users take lifecycle actions on a compose stack or container (down, pause, restart, shell) safely, with previews and confirmations scaled to how destructive the action is.

## Requirements

### Requirement: Restart
The system SHALL restart the selected stack or container on request, with no confirmation.

#### Scenario: Restart a container
- **WHEN** the user presses the restart key with a container selected
- **THEN** that container is restarted
- **AND** the result (success or failure) appears in the command log

#### Scenario: Restart a stack
- **WHEN** the user presses the restart key with a stack selected
- **THEN** all containers of that stack are restarted

### Requirement: Pause and unpause
The system SHALL toggle pause on the selected stack or container: pause if running, unpause if paused.

#### Scenario: Pause a running container
- **WHEN** the user presses the pause key on a running container
- **THEN** the container is paused and its state shows as paused

#### Scenario: Unpause
- **WHEN** the user presses the pause key on a paused container
- **THEN** the container is unpaused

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

### Requirement: Interactive shell
The system SHALL open an interactive shell inside the selected container, handing over the terminal and returning to the app when the shell exits.

#### Scenario: Open shell
- **WHEN** the user presses the shell key on a running container
- **THEN** the terminal is handed to a shell in that container

#### Scenario: Return
- **WHEN** the user exits the shell
- **THEN** the app resumes with its previous selection and layout intact

#### Scenario: Shell unavailable
- **WHEN** the container is not running, or has no usable shell
- **THEN** the system explains why and does not exit the app

### Requirement: Actions never block the UI
The system SHALL run actions without freezing the interface and indicate progress while they run.

#### Scenario: Long-running action
- **WHEN** an action takes several seconds
- **THEN** the UI remains responsive and shows the action as in progress until it completes

### Requirement: Action failures are explained
The system SHALL report a failed action with the command's error output and a plain-English summary.

#### Scenario: Command fails
- **WHEN** an action exits non-zero
- **THEN** the command log marks it failed and the error is shown in the warning/error style
