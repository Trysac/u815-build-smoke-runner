# Project record

## Objective

A Windows smoke runner that starts a copied game build from a long path with spaces, follows log markers per step within time limits, takes a screenshot, closes the game and its child processes, and reports the result as a `tool-report.v1` document.

## Scope

- In scope: Windows runs of Unity and Unreal builds; the `run` and `manifest` commands; the public API described in [README.md](../README.md).
- Out of scope: playing a full match, consoles, mobile platforms. No dependencies beyond the Go standard library.

## Timeline

| Date       | Event                                                    |
| ---------- | -------------------------------------------------------- |
| 2026-12-31 | Specification recorded (factory batch 63, section U815). |
| 2027       | Repository created from the factory utility template.    |

## Effort metrics

Values are filled in by the factory once measured; until then they read "pending measurement".

| Metric                  | Value               |
| ----------------------- | ------------------- |
| Tokens (input / output) | 486038 / 126001     |
| Hours (human)           | pending measurement |
| Cost (USD)              | 0.9038              |
