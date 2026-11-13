# image-freshness Specification

## Purpose

Shows which image each service of a compose stack is running, how old it is and whether a newer one exists upstream, so stale cached images are visible instead of silent.

## Requirements

### Requirement: Images view
The system SHALL provide an images view for the selected stack listing, per service, the image reference, its age, a freshness status and its size, and SHALL let the user switch between it and the containers table.

#### Scenario: Open the images view
- **WHEN** the user presses the images key with a stack selected
- **THEN** the right pane shows one row per service with image, age, status and size
- **AND** the key hints change to the images view's keys

#### Scenario: Switch back
- **WHEN** the user presses the images key again
- **THEN** the containers table is shown with the same stack and selection

#### Scenario: No stack
- **WHEN** no stack is selected
- **THEN** the images view shows an empty state instead of rows

### Requirement: Image age
The system SHALL show each image's age as the time since the image was created, in a compact form, and SHALL NOT present it as the time since it was pulled.

#### Scenario: Old image
- **WHEN** an image was created 70 days ago
- **THEN** its age reads as roughly 70 days

#### Scenario: Age colour without an upstream answer
- **WHEN** the upstream check could not answer and the image is older than 60 days
- **THEN** the age is shown in the caution style
- **AND** an image younger than that is shown in the normal style

### Requirement: Upstream freshness check
The system SHALL, on a best-effort basis, compare each pulled image's local digest with the registry's current digest for the same reference and report it as current, newer available, or unknown. The check SHALL NOT pull, modify or remove any image.

#### Scenario: Newer image upstream
- **WHEN** the registry's digest for the reference matches neither the local index digest nor the local digest for this platform
- **THEN** the status is "newer available"

#### Scenario: Up to date
- **WHEN** the registry's digest matches the local digest
- **THEN** the status is "current"

#### Scenario: Registry unreachable
- **WHEN** the registry cannot be reached, requires credentials the user lacks, no longer has the tag, or the build tooling needed for the check is missing
- **THEN** the status is "unknown" and the image's age is still shown
- **AND** no error banner appears and the rest of the view keeps working

#### Scenario: Checks do not block
- **WHEN** upstream checks are in progress
- **THEN** the view is usable and shows a checking indicator on rows that are still pending

#### Scenario: Not logged
- **WHEN** upstream checks run in the background
- **THEN** they do not add entries to the command log

#### Scenario: Re-check
- **WHEN** the user asks for a re-check
- **THEN** the cached answers are discarded and every pulled image is checked again

#### Scenario: Cached answers
- **WHEN** the user leaves and re-opens the images view within ten minutes
- **THEN** the earlier answers are shown immediately without new registry requests

### Requirement: Locally built images
The system SHALL identify services that are built from a Dockerfile and show them as built locally, with their age, without claiming an upstream comparison.

#### Scenario: Built service
- **WHEN** a service has a build section
- **THEN** its status reads "built locally" and no upstream check is made for it

### Requirement: Recreate needed
The system SHALL flag a service whose running container was created from an image that is no longer the one its reference points to locally, because the image was updated after the container started.

#### Scenario: Pulled but not recreated
- **WHEN** a newer image was pulled for a service's reference but its container still runs the previous image
- **THEN** the status is "pulled, not recreated"
- **AND** the explainer says that restarting does not switch images and that recreating does

#### Scenario: Container on current image
- **WHEN** the container runs the image its reference currently points to
- **THEN** no recreate flag is shown

### Requirement: Stale-reason explainers
The system SHALL explain each status in plain English, including why the image is stale and the exact command that fixes it.

#### Scenario: Newer available
- **WHEN** the user opens the explainer on a "newer available" row
- **THEN** it states that Compose does not re-pull a tag that already exists locally
- **AND** it shows the pull-and-recreate commands for that service

#### Scenario: Built locally
- **WHEN** the user opens the explainer on a built service
- **THEN** it states that building reuses cached base layers unless told to pull, and shows the build command with the pull option

#### Scenario: Unknown
- **WHEN** the user opens the explainer on an "unknown" row
- **THEN** it states that the registry could not be checked and that the age is the only indicator

### Requirement: Unset environment warning
The system SHALL warn on the images view when the stack's compose files reference variables that are not set in the environment the app was started from, and SHALL name them.

#### Scenario: Variable not set
- **WHEN** compose reports that a variable used by the stack's files is not set
- **THEN** the images view shows a caution banner naming the variable
- **AND** explains that pulls, builds and recreates are disabled until the app is started with it set
