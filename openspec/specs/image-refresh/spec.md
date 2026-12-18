# image-refresh Specification

## Purpose

Lets a user bring a service up to date in one action by choosing the right pull or build for it and recreating its container, without knowing the Compose commands involved.

## Requirements

### Requirement: Make fresh
The system SHALL offer a make-fresh action for the selected service, and one for every service of the stack, that fetches a current image and recreates the affected containers.

#### Scenario: Pulled service
- **WHEN** the user makes a pulled service fresh
- **THEN** the plan is to pull that service's image and then recreate its container without recreating the services it depends on

#### Scenario: Built service
- **WHEN** the user makes a built service fresh
- **THEN** the plan is to build it with the option that re-fetches its base image and then recreate its container

#### Scenario: Whole stack
- **WHEN** the user makes the whole stack fresh
- **THEN** the plan lists the steps for every service, choosing pull or build per service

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

### Requirement: No-cache option
The system SHALL let the user add the no-cache option to builds in the plan before confirming, and SHALL show the plan's commands change accordingly.

#### Scenario: Toggle
- **WHEN** the user toggles no-cache on a plan that contains a build
- **THEN** every build command in the plan includes the no-cache option

#### Scenario: Pull-only plan
- **WHEN** the plan contains no builds
- **THEN** the toggle is not offered

### Requirement: Stop on first failure
The system SHALL stop at the first failing step, leave later steps unrun, and keep the previous container running when a pull or build fails.

#### Scenario: Pull fails
- **WHEN** pulling a service's image fails
- **THEN** that service's container is not recreated and keeps running its previous image
- **AND** the failure is shown with its plain-English summary and the raw output

#### Scenario: Build fails
- **WHEN** a build fails
- **THEN** the same applies and the failing command is marked failed in the log

### Requirement: Only running services are recreated
The system SHALL recreate only services that currently have a running or paused container; for other services it SHALL fetch the image and not start them.

#### Scenario: Stopped service
- **WHEN** a service in the plan has no running container
- **THEN** its image is pulled or built and it is not started
- **AND** the result says it was left stopped

### Requirement: Refuse with unset variables
The system SHALL refuse to start a plan, and say why, when the stack's compose files reference variables that are not set, so a blank image name is never pulled, built or recreated.

#### Scenario: Variable unset
- **WHEN** the user starts a plan and compose reports an unset variable
- **THEN** no command that changes anything runs
- **AND** the message names the variable and says to start the app with it set

### Requirement: Long-running steps
The system SHALL allow pulls and builds to run for many minutes without freezing the interface, with a progress indication naming the current step.

#### Scenario: Slow pull
- **WHEN** a pull takes several minutes
- **THEN** the interface stays responsive and the status line names the step and the service
- **AND** the step is not abandoned by the short timeouts used for background refreshes

### Requirement: Freshness updates after a refresh
The system SHALL refresh the stack's data and re-check upstream freshness for the affected services after a plan finishes.

#### Scenario: Success
- **WHEN** a pulled service is made fresh successfully
- **THEN** its row reads "current" and its age reflects the new image

### Requirement: One-off containers are excluded
The system SHALL NOT include containers created by one-off runs in a plan, and SHALL say so when one is selected.

#### Scenario: Selected one-off container
- **WHEN** the user tries to make a one-off container fresh
- **THEN** the system explains that one-off containers cannot be targeted by service and runs nothing
