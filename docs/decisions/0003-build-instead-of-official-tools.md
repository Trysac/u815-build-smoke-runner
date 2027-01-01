# Build a smoke runner instead of using an official tool

Status: accepted

## Context

Checked on 2026-12-31. Unity Test Framework runs Edit Mode and Play Mode tests, also in a built player. The [page read](https://docs.unity.com/en-us/engine/6000.3/manual/programming-environment/test-framework-introduction) describes no check of a finished release build from the outside: start the executable as a player does, from a long path, without touching the user's saves. Unreal's Gauntlet starts packaged builds; what it covers is discussed in [gauntlet-coverage.md](../gauntlet-coverage.md) and was not measured.

## Decision

Build a small external runner that needs no test code in the release build except two printed markers. It works the same for Unity, Unreal and other executables.

## Consequences

A project that already runs Gauntlet may not need this tool. Without markers the runner can only report that the game opens, stays open and logs no errors, and it says so. If an engine ships an equivalent check, this decision must be reviewed.
