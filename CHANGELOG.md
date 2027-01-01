# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Add the build-smoke-runner library and `smoke` command: `run` executes a copied game build from a long path with spaces against a marker plan and emits `tool-report.v1`; `manifest` emits `build-manifest.v1`; both schemas are embedded and validated.
- Find a system error dialog on Windows by its window, even when the game logs nothing.
- Save only the game window as the screenshot. Without a game window the run fails with `screenshot-failed`; the desktop is never captured.
- Detect exception type names such as `FileNotFoundException` as log errors.
- Embed the original C5 and C7 contracts and support their lookahead patterns.
- Initial project structure from the factory utility template.
