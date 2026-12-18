# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-18

### Added

- Terminal UI listing Docker Compose stacks and their containers, with restart, pause, shell and `down` actions that show the exact command run.
- Plain-English explainer cards (`?`) and failure summaries.
- Images view: age and upstream freshness per service, and `f`/`F` to pull or build then recreate.
- Fresh-start wizard (`W`) with preview and typed confirmation.
- Volumes view: every volume on the machine with owner, status, size and age; read-only peek; marked deletion with confirmation scaled to the data at risk.
- `--version` flag.
- MIT license.

[Unreleased]: https://github.com/rewdy/docker-dude/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/rewdy/docker-dude/releases/tag/v0.1.0
