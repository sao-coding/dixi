# Changelog

All notable changes to Dixi are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Exchanges are now split by whole conversation into learning, validation and test sets. Validation and test conversations are never shown to the AI as examples.
- A local "shape table" of how long your turns are and how many messages you send at once, overall and per relationship. Each chat reply gets an upper limit drawn from it.
- Replies are tidied by code after the AI writes them: split into separate messages, end punctuation you never type removed, AI-sounding words you avoid taken out. Articles are tidied too, without the message limit.
- Examples sent with each reply now mix 3–5 similar past exchanges with about 10 random everyday ones from the same relationship.
- Building the skill file can now write error cards (where the AI's guess differed from what you really said), contrast notes (how you differ from others), and tested behaviour hypotheses. It then keeps the best-scoring version. The consent screen shows how many extra AI calls this takes.
- "Voice folder" export: SKILL.md, AGENTS.md, system-prompt.md, the learning exchanges, style and shape data, error cards, and the `dixi-voice` helper (`context`, `tidy`, `check`) for Windows, Linux and macOS.
- Trial chat can pretend to be talking with a chosen friend, using your recent real messages with them as history.
- Optional critique pass in Settings (off by default) that rewrites a reply up to twice.
- The "Which one is me?" quiz asks who is answering, you or a friend, and keeps the two scores apart.
- Group and Discord server share images now include every section from their page that has no quoted messages: who starts topics and gets answers, how long topics wait for a reply, night owls, lurkers, who answers whom, and how you talk there compared with one-to-one. A new option lists everyone in these rankings instead of the top five.

### Changed

- The skill file and prompts only describe habits at the two ends ("almost never" and "almost always"), each with its count, plus the laughs, particles and emoji you actually use. Middle ratios and averages are no longer written in. The stats pages still show every number.
- Exchanges are no longer dropped for mentioning a name or a sensitive topic. Only contact details (links, emails, @handles, phone or account numbers, street addresses) are filtered automatically. Words you mask yourself are still masked.
- Saved analysis is recomputed once after updating, because the stats version changed.
- The README now has a download link near the top and step-by-step instructions, including the Windows SmartScreen prompt.

### Fixed

- Share images taller than 6,400 px were cut off at the bottom. The canvas now grows to fit.
- Ruler labels on share images could run together, such as "8" and "10 chars" reading as "810 chars".
- Pinned exchanges no longer disappear when their conversation falls into the validation set.
- Splitting merged accounts no longer moves a friend's quiz answers to the wrong version.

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

[Unreleased]: https://github.com/sao-coding/dixi/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/sao-coding/dixi/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/sao-coding/dixi/releases/tag/v0.1.0
