# Spec Delta

## MODIFIED Requirements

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
