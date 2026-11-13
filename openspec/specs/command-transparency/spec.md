# command-transparency Specification

## Purpose

Teaches users the Docker Compose CLI as they use the app, by always showing the exact command run and explaining items and actions in plain English.

## Requirements

### Requirement: Command log
The system SHALL display a log of every Docker command it runs, showing the full command line, outcome and duration.

#### Scenario: Action runs
- **WHEN** the user performs an action such as restart
- **THEN** the log shows the exact command, e.g. `docker compose -p <stack> restart <service>`, with success or failure and elapsed time

#### Scenario: Copyable
- **WHEN** the user views a log entry
- **THEN** the command is shown in a form that can be pasted into a terminal and run as-is

#### Scenario: Background refreshes
- **WHEN** the app polls for data
- **THEN** routine polling commands do not clutter the log

### Requirement: Plain-English explainers
The system SHALL show a plain-English explanation for the focused item or action when the user presses the explain key.

#### Scenario: Explain an action
- **WHEN** the user presses the explain key on the down action
- **THEN** the system explains that down removes containers and networks but keeps volumes, and what the volume-removing variant does additionally

#### Scenario: Explain a state
- **WHEN** the user presses the explain key on a container
- **THEN** the system explains the container's current state and what actions are available

#### Scenario: Dismiss
- **WHEN** the user presses the explain key again or escape
- **THEN** the explanation closes and focus returns to where it was

### Requirement: Key hints
The system SHALL show the keys available in the current context at all times.

#### Scenario: Context changes
- **WHEN** focus moves between panes or a prompt opens
- **THEN** the key hint bar updates to the keys valid there

### Requirement: Responsive visual treatment
The system SHALL render the branded header and textured chrome, and degrade gracefully on small or limited terminals.

#### Scenario: Wide terminal
- **WHEN** the terminal is wide enough for the banner
- **THEN** the banner is shown with the blue-to-green gradient

#### Scenario: Narrow terminal
- **WHEN** the terminal is below the minimum width for the banner
- **THEN** the banner collapses to a one-line title

#### Scenario: Limited colour or glyph support
- **WHEN** the terminal lacks true colour or Unicode support
- **THEN** the app falls back to a reduced palette and ASCII textures and remains fully usable

#### Scenario: Semantic colour
- **WHEN** the app signals state
- **THEN** green indicates running or success, amber indicates caution, and red indicates destructive actions or errors
