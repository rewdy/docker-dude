# fresh-start Specification

## Purpose

Gives users a guided wipe-and-rebuild for a stack: choose what to throw away, see how much space each choice frees, preview the ordered steps, and run them safely.

## Requirements

### Requirement: Wizard options
The system SHALL offer a fresh-start wizard for the selected stack with checkboxes for removing the stack's images, its volumes and the build cache, with the containers always removed, and a checkbox for starting the stack again afterwards.

#### Scenario: Open
- **WHEN** the user opens the wizard on a stack
- **THEN** containers are shown as always removed, images, volumes and build cache are unticked, and starting again is ticked

#### Scenario: Tick and untick
- **WHEN** the user toggles an option
- **THEN** the plan preview and the confirmation required update immediately

### Requirement: Sizes
The system SHALL show next to each option how much disk space it covers, and SHALL mark a size it cannot determine as unknown rather than omitting or guessing it. If the stack's volumes or their sizes cannot be read, the volumes option SHALL show an unknown size and remain usable.

#### Scenario: Sizes known
- **WHEN** the wizard opens
- **THEN** images show the total size of the images the stack uses, volumes show the total size of the stack's volumes, and build cache shows its total size

#### Scenario: Stack without volumes
- **WHEN** the stack has no named volumes
- **THEN** the volumes option says there are none and cannot be ticked

#### Scenario: Unknown size
- **WHEN** a size cannot be read
- **THEN** it is shown as unknown and the option remains usable

#### Scenario: Volume list unreadable
- **WHEN** the source of volume sizes fails so neither sizes nor volume names are available
- **THEN** the volumes option says the size is unknown
- **AND** the option can still be ticked

### Requirement: Build cache is global
The system SHALL state on the build-cache option that the cache is shared by every project on the machine and that clearing it slows the next build of all of them.

#### Scenario: Warning shown
- **WHEN** the build-cache option is displayed
- **THEN** it carries the global-scope warning in the caution style

### Requirement: Ordered preview
The system SHALL show the exact commands in the order they will run: remove containers (and volumes and images when ticked), clear build cache when ticked, fetch fresh images, start the stack, and SHALL include the dry-run result of the removal step. The user SHALL be able to inspect every command before confirming, and confirmation SHALL be unavailable when the dry run failed.

#### Scenario: Everything ticked
- **WHEN** images, volumes, build cache and start-again are ticked
- **THEN** the preview lists the removal, the cache clear, the pull or build per service, and the start, in that order

#### Scenario: Containers only
- **WHEN** nothing but containers is selected and start-again is unticked
- **THEN** the preview lists only the removal

#### Scenario: Preview longer than the screen
- **WHEN** the command list does not fit on the screen
- **THEN** the user can inspect every command before confirming
- **AND** the number of hidden commands is shown

#### Scenario: Dry run failed
- **WHEN** the dry run of the removal step failed
- **THEN** the wizard explains that the plan cannot be reviewed
- **AND** no confirmation is offered

### Requirement: Tiered confirmation
The system SHALL require a single keypress when only containers are removed, and SHALL require typing the stack name exactly when images, volumes or the build cache are selected, in the destructive style.

#### Scenario: Containers only
- **WHEN** only containers are selected
- **THEN** one keypress confirms

#### Scenario: Any deletion of data or images
- **WHEN** volumes, images or build cache are ticked
- **THEN** the plan runs only after the exact stack name is typed

#### Scenario: Wrong name
- **WHEN** the typed text does not match the stack name
- **THEN** nothing runs

### Requirement: Check before destroying
The system SHALL verify that the stack can be started again, including that its compose files' variables are set, before running any destructive step when start-again is ticked.

#### Scenario: Cannot restart
- **WHEN** start-again is ticked and the compose files reference an unset variable
- **THEN** nothing is removed
- **AND** the message names the variable

### Requirement: Shared resources are kept
The system SHALL leave alone any image or network still used by something outside the stack, report it with the reason, and SHALL NOT treat that as a failure. Resources reported as kept by the dry run SHALL also appear in the result of the run with their reasons.

#### Scenario: Image used elsewhere
- **WHEN** an image of the stack is also used by another container
- **THEN** it is kept and listed as kept because it is in use

#### Scenario: Network used elsewhere
- **WHEN** the dry run reports a network still in use outside the stack
- **THEN** the result lists the network as kept with the reason
- **AND** it is not reported as a failed step

### Requirement: Execution
The system SHALL run the steps in order, stop at the first failure, log every command, and report which steps completed and which did not. Recovery after a failure SHALL stay bound to the stack whose files were captured before the run.

#### Scenario: Failure midway
- **WHEN** a pull fails after the containers were removed
- **THEN** later steps do not run
- **AND** the result lists the completed steps and the failed one, and explains that the stack is currently down

#### Scenario: Success without starting again
- **WHEN** the plan completes with start-again unticked
- **THEN** the result says the stack is down and will no longer appear in the stack list

#### Scenario: Recovering a stack that left the list
- **WHEN** a failure left the stack down and it no longer appears in the stack list
- **THEN** the result shows the exact command to finish or restart that stack using its captured files
- **AND** offers no key that would act on whichever stack is currently selected

### Requirement: Stack remembered during the run
The system SHALL keep the stack's compose files and project directory for the duration of the run, because the stack disappears from the stack list once its containers are removed.

#### Scenario: Start after removal
- **WHEN** the removal step has finished and start-again is ticked
- **THEN** the start step uses the same compose files as the removal step
