# build-smoke-runner

Windows smoke runner for Unity and Unreal builds. It copies a build to a temporary folder with a long path containing spaces, starts it with its data in a new folder, follows log markers step by step against the time limits of a plan, takes a screenshot, closes the game and every child process, and writes a `tool-report.v1` JSON report.

## Problem

A game that works in the editor does not always work as shipped. Missing content files, long install paths, and system error dialogs that keep the process alive are often found only by players. This tool runs a packaged build and checks it against a plan of log markers and time limits.

## Install

From the repository, until the package is published:

```
go install github.com/Trysac/u815-build-smoke-runner/cmd/smoke@latest
```

## Usage

```
smoke run game.exe --plan plan.json --out smoke-out
smoke manifest build-folder --version 1.0.0 --commit abc1234 --engine unity --platform windows
```

Example plan (the limits are examples; choose your own):

```json
{"engine":"unity","args":["-logFile","-"],"steps":[{"name":"menu_ready","marker":"SMOKE:menu_ready","timeout_ms":30000},{"name":"match_started","marker":"SMOKE:match_started","timeout_ms":30000}]}
```

The game must write its markers to its log, and the log must reach standard output. For Unity use `-logFile -`: with `-logFile <file>` the player sends its standard output to that file and no marker reaches this tool.

Plan fields: `engine` (`unity` or `unreal`), `steps` (each with `name`, `marker`, `timeout_ms`), `alive_ms` (required when there are no steps), `isolation` (default true), `save_dir` (used when `isolation` is false), `error_pattern` (by default, lines with the words error, fatal or assert, or with any exception type name), `args`.

Exit codes: 0 pass or advisory, 1 findings with severity error, 2 usage or configuration error, 3 not measured. When combining a batch, 2 wins, then 3, then 1 (`CombineExitCodes`).

From Go:

```go
package main

import ("os"; bsr "github.com/Trysac/u815-build-smoke-runner")

func main() {
os.Exit(bsr.Main([]string{"run", "game.exe", "--plan", "plan.json"}, os.Stdout, os.Stderr))
}
```

## Public API

- `Main(args []string, stdout, stderr io.Writer) int`: runs the `run` and `manifest` commands and returns the exit code.
- `CombineExitCodes`: combines batch exit codes (2 wins, then 3, then 1).
- Errors are `*Error` values with a stable `Code`, for example `plan-missing` (exit 2), `no-limit`, `timeout`, `process-exited` (names the waiting step), and `process-still-alive`.

Limits: plan 1 MiB, 100 steps, 50 args, time limits from 1 ms to 1 h, log lines 1 MiB, 10 reported error lines, 100000 files copied or listed, validated documents 10 MiB.

## What is checked

- Missing content files, reported with the log line.
- A game that closes before a step is reached (`process-exited`).
- A missing marker or a step over its time limit (`timeout`).
- A system error dialog that keeps the process alive (`process-still-alive`). On Windows the dialog window itself is looked for, so a dialog without any log line is found too; elsewhere only a logged error line reveals it.
- Error lines in the log, even when the exit code is 0.
- A step without `timeout_ms` is reported as `no-limit` and nothing is launched.
- With no steps, the plan must set `alive_ms`; the report then claims only that the build opens, does not close, and logs no errors, and says that nothing else was verified.

The Unity helper is at `docs/engine/unity/SmokeSupport.cs`, the Unreal snippet at `docs/engine/unreal/smoke-snippet.md`, and the Gauntlet coverage note at `docs/gauntlet-coverage.md` (to be confirmed).

## Status

The tests use a small fake game, a copy of the test binary, that reproduces the failures. On 2027-01-01 the tool was also run on Windows 11 with a player built by Unity 6000.3.27f1: the complete build passed with a screenshot, and the same build without a content file, closing after 5 seconds, and never reaching the menu each failed with the expected rule. The screenshot holds only the game window; if the game shows none, the run fails instead of capturing the desktop. The Unreal snippet has not been built, so the Unreal part is not verified with a real build.

Security notes and the threat model: [docs/SECURITY.md](docs/SECURITY.md).
