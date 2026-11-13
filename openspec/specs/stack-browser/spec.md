# stack-browser Specification

## Purpose

Lets users see every Docker Compose stack on their machine and the containers in each, in a Docker Desktop-style view, without remembering CLI commands.

## Requirements

### Requirement: List compose stacks
The system SHALL list all Docker Compose stacks reported by Docker, showing each stack's name, status summary (e.g. "4 up") and config file paths.

#### Scenario: Stacks are running
- **WHEN** the app starts and one or more compose stacks exist
- **THEN** each stack is listed with its name and running-container count
- **AND** the first stack is selected

#### Scenario: No stacks
- **WHEN** no compose stacks exist
- **THEN** the stack pane shows an empty state message instead of a blank list

### Requirement: Show containers for the selected stack
The system SHALL show a table of the selected stack's containers with service, container name, container id, image, state and published ports.

#### Scenario: Selection changes
- **WHEN** the user selects a different stack
- **THEN** the containers table shows that stack's containers

#### Scenario: Built image
- **WHEN** a service's image is built locally rather than pulled
- **THEN** the image column identifies it as built, alongside its image name

#### Scenario: Narrow terminal
- **WHEN** the terminal is too narrow for all columns
- **THEN** lower-priority columns (container id first) are hidden and the table remains readable

### Requirement: Keep data current
The system SHALL refresh stack and container data periodically and after any action it performs.

#### Scenario: State changes outside the app
- **WHEN** a container is stopped from another terminal
- **THEN** the table reflects the new state within the refresh interval

#### Scenario: After an action
- **WHEN** the user completes an action such as restart
- **THEN** the table refreshes without manual input

### Requirement: Report Docker availability problems
The system SHALL detect a missing Docker CLI, an unreachable Docker daemon, or an unsupported Compose version at startup and explain the problem and how to fix it.

#### Scenario: Daemon not running
- **WHEN** the Docker daemon is unreachable
- **THEN** the app shows a plain-English message stating that Docker is not running, rather than a raw error or an empty list
