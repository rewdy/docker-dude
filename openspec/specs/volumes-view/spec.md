# volumes-view Specification

## Purpose

Shows every Docker volume on the machine with who owns it, whether anything is using it, how big it is and how old, and lets the user look inside one, so stale data can be told apart from data that matters.

## Requirements

### Requirement: Volumes view
The system SHALL provide a volumes view, toggled from the main screen the same way as the images view, that lists every volume on the machine regardless of which stack is selected.

#### Scenario: Open the view
- **WHEN** the user presses the volumes key
- **THEN** the right pane shows one row per volume with its name, owner, status, size and age
- **AND** the key hints change to the volumes view's keys

#### Scenario: Leave the view
- **WHEN** the user presses the volumes key again
- **THEN** the previous view (containers or images) is restored with the same stack and selection

#### Scenario: Selected stack does not limit the list
- **WHEN** a different stack is selected while the volumes view is open
- **THEN** the list still contains every volume
- **AND** the selected stack's own volumes are marked so they stand out

#### Scenario: No volumes
- **WHEN** the machine has no volumes
- **THEN** the view shows an empty state instead of rows

### Requirement: Owner
The system SHALL show which compose stack owns a volume, taken from the volume's compose project label, and SHALL show volumes without that label as having no owner rather than guessing one.

#### Scenario: Compose volume
- **WHEN** a volume carries a compose project label
- **THEN** its owner is that project's name

#### Scenario: Unlabelled volume
- **WHEN** a volume has no compose project label
- **THEN** its owner reads as none
- **AND** its name is shown in full so it can be recognised

#### Scenario: Anonymous volume
- **WHEN** a volume's name is a 64-character hexadecimal string
- **THEN** it is marked as anonymous and its name is shortened for display

### Requirement: Usage status
The system SHALL show whether a volume is in use, using Docker's own record of containers that reference it, counting stopped containers as users.

#### Scenario: Used by a running container
- **WHEN** a running container mounts the volume
- **THEN** the status is in use

#### Scenario: Used only by a stopped container
- **WHEN** only a stopped container mounts the volume
- **THEN** the status is in use, because Docker will refuse to delete it

#### Scenario: Unused volume
- **WHEN** no container references the volume
- **THEN** the status is unused

#### Scenario: Unused but its stack is down
- **WHEN** a volume is unused and its owner stack has no containers
- **THEN** the status reads as unused, stack is down
- **AND** the explainer warns that the data may be a stopped stack's database

### Requirement: Size and age
The system SHALL show each volume's size as Docker reports it and its age as the time since it was created, and SHALL show an unreadable size as unknown rather than zero.

#### Scenario: Known size
- **WHEN** Docker reports a size
- **THEN** it is shown in a compact form such as 66MB or 1.9GB

#### Scenario: Empty volume
- **WHEN** Docker reports 0B
- **THEN** the size reads 0B and the volume is marked empty

#### Scenario: Unknown size
- **WHEN** a size cannot be read
- **THEN** it reads unknown and the volume stays selectable

#### Scenario: Total
- **WHEN** the view is open
- **THEN** it shows the total size of the volumes currently listed and the total of those that are unused

### Requirement: Filters and sort
The system SHALL let the user narrow the list to all volumes, unused volumes, anonymous volumes, or one stack's volumes, and sort it by size, age or name, and SHALL show which filter and sort are active.

#### Scenario: Cycle filters
- **WHEN** the user presses the filter key
- **THEN** the list narrows to the next filter and the title names it
- **AND** the totals reflect only the rows listed

#### Scenario: Cycle sort
- **WHEN** the user presses the sort key
- **THEN** the list is reordered by the next sort order and the title names it

#### Scenario: Default
- **WHEN** the view is first opened
- **THEN** all volumes are listed, largest first

#### Scenario: Filter hides marked volumes
- **WHEN** a filter excludes a volume the user had marked
- **THEN** the mark is kept but not counted in anything shown for deletion until the volume is listed again

#### Scenario: Selection survives refresh
- **WHEN** the list refreshes or is re-sorted
- **THEN** the selected volume stays selected by name

### Requirement: Peek at contents
The system SHALL let the user look at what a volume contains, listing its top-level entries with sizes, using a short-lived container that mounts the volume read-only and is removed afterwards.

#### Scenario: Peek at an unused volume
- **WHEN** the user presses the peek key on a volume
- **THEN** a card lists the volume's top-level files and folders with their sizes and the total
- **AND** the command that produced it is shown and added to the command log

#### Scenario: Read only
- **WHEN** a peek runs
- **THEN** the volume is mounted read-only and nothing in it can change

#### Scenario: Volume in use
- **WHEN** the volume is in use by a running container
- **THEN** peek still works, since a read-only mount does not disturb the running container

#### Scenario: Empty volume
- **WHEN** the volume has no entries
- **THEN** the card says it is empty

#### Scenario: Long listings
- **WHEN** a volume has more entries than fit
- **THEN** the card shows the largest first, scrolls, and says how many more there are

#### Scenario: No helper image
- **WHEN** no small helper image exists locally
- **THEN** peek says so and names what is needed, and the application does not pull one

#### Scenario: Peek is slow or fails
- **WHEN** the helper container fails or exceeds its time limit
- **THEN** the card shows the plain-English reason and the raw output, and no helper container is left behind

### Requirement: Volume explainers
The system SHALL explain each volume state, the filters, peek and deletion in plain English on request.

#### Scenario: Explain a status
- **WHEN** the user opens the explainer on a volume
- **THEN** it explains that volume's status and what the user can do, with the exact command for any action

#### Scenario: Explain unlabelled volumes
- **WHEN** the volume has no owner
- **THEN** the explainer says how to find out what it holds, by peeking, and why Docker cannot say who made it
