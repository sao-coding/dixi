# Changelog

All notable changes to Dixi are listed here. New entries are written by release-please from commit messages. Versions follow [Semantic Versioning](https://semver.org/).

## [0.3.0](https://github.com/sao-coding/dixi/compare/v0.2.0...v0.3.0) (2027-01-01)


### Added

* **settings:** check GitHub for a new version and open its download page ([#4](https://github.com/sao-coding/dixi/issues/4)) ([e95a91c](https://github.com/sao-coding/dixi/commit/e95a91cb424e3ed836ff2f1d8dc82b37c5839ad6))

## [0.2.0](https://github.com/sao-coding/dixi/compare/v0.1.1...v0.2.0) (2027-01-01)


### Added

* rebuild the voice twin around real exchanges and code-side limits ([#1](https://github.com/sao-coding/dixi/issues/1)) ([9484e2c](https://github.com/sao-coding/dixi/commit/9484e2cb6345c7346c79a47bd3aa20d9d94f5281))


### Documentation

* add a clear download link and steps to the READMEs. ([9484e2c](https://github.com/sao-coding/dixi/commit/9484e2cb6345c7346c79a47bd3aa20d9d94f5281))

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
