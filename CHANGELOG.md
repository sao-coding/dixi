# Changelog

All notable changes to Dixi are listed here. New entries are written by release-please from commit messages. Versions follow [Semantic Versioning](https://semver.org/).

## [0.1.1] - 2026-12-29

### Added

- Computed pages (recaps, rankings, journeys, the conversation list) are stored in SQLite, so they open without reloading the whole history.

### Changed

- Discord replies use the Reply button to tell who is answering whom, and fall back to timing only when nobody pressed it.

### Fixed

- Group rankings keep the same order every time.
- The date picker refreshes once history has loaded.

## [0.1.0] - 2026-12-29

First public release.

