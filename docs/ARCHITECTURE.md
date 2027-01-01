# Architecture

`build-smoke-runner` is one Go package (`buildsmokerunner`) plus a thin command (`cmd/smoke`). It uses the standard library only.

| File | Responsibility |
|---|---|
| `plan.go` | Parses and validates the plan (engine, steps with marker and `timeout_ms`, `alive_ms`, isolation, error pattern). |
| `smoke.go` | Copies the build, starts it, follows log markers, takes the screenshot, shuts the process tree down, builds the report. |
| `proc_unix.go`, `proc_windows.go` | Process-tree kill and screen capture per platform. |
| `dialog_windows.go` | Finds an open system dialog (`#32770`) owned by the process tree of the game. |
| `report.go` | `tool-report.v1` types, verdict and exit code. |
| `manifest.go` | `build-manifest.v1` generation. |
| `schema.go` | Small JSON-Schema subset validator; embeds the schemas from `internal/schemas/` with `go:embed`. |
| `cli.go` | The `run` and `manifest` commands. |

## Run flow

1. If the plan is missing, the error is `plan-missing` (exit 2). If no executable is given, the verdict is `not_measured` (exit 3). Nothing is launched in either case.
2. A step without `timeout_ms` is a `no-limit` error; nothing is launched.
3. The folder of the executable is copied to `<temp>/long path with spaces/build`. Data goes to a new `<temp>/long path with spaces/data` folder, passed as `--smoke-data-dir` (Unity) or `-UserDir=` (Unreal).
4. If the plan sets `isolation: false`, the save folder named in `save_dir` is copied to `save-backup` in the output folder (never overwritten), and the report says `not isolated`. The save folder is only read.
5. Standard output and standard error of the game form one log stream. Each step waits for its marker within its own limit. A timeout is rule `timeout`, unless a system dialog of the game is open (Windows, found by window class) or the log already matched the error pattern; then it is `process-still-alive`. If the process exits while a step is waiting, the rule is `process-exited`, naming the step.
6. After the last step a screenshot is taken. On Windows it holds only the largest visible window of the game (`capture_windows.go`), never the desktop, because other windows may show private content. No window, a flat single-colour image or a window that does not answer in 10 seconds gives `screenshot-failed`. The process tree is then killed in every case (process group on Unix, `taskkill /T` on Windows), and lines still in the pipe are read. Lines that match the error pattern fail the run even if the exit code was 0.
7. With no steps, the plan must give `alive_ms`; the report claims only that the build opens, does not close, and logs no errors. An open system dialog fails the run.

## Limits

Plan 1 MiB, 100 steps, 50 args, time limits 1 ms to 1 h, log lines 1 MiB, 10 reported error lines, 100000 files copied or listed, validated documents 10 MiB. Errors are `*Error` values with a stable `Code`.

## Safety

Only the temporary copy is deleted, never the user's files. Output paths are relative to the checked root. Local absolute roots that appear in log lines or errors are replaced by `<run>`.
