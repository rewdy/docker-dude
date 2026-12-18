# Spec Delta

## MODIFIED Requirements

### Requirement: Plan shown before running

The system SHALL show the exact commands of the plan, state that matching containers will be briefly interrupted and that volumes are kept, and SHALL require a single keypress to proceed. The user SHALL be able to inspect every command in the plan before confirming, regardless of terminal size.

#### Scenario: Confirm
- **WHEN** the user confirms the plan
- **THEN** the steps run in order and each command is added to the command log

#### Scenario: Cancel
- **WHEN** the user cancels the plan
- **THEN** nothing is changed

#### Scenario: Plan longer than the screen
- **WHEN** the plan has more commands than fit on the screen
- **THEN** the user can inspect every command before confirming
- **AND** the number of hidden commands is shown
