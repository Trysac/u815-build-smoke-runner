# Follow the game log through a pipe and classify failures by step

Status: accepted (generated, pending human review)

## Context

A shipped build can fail in ways the editor hides: missing content, long paths, hidden error dialogs. The runner must judge a build without modifying the user's files, leave no child process behind, and give each failure a stable rule name in a tool-report.v1 report.

## Decision

Copy the build to a temporary folder named 'long path with spaces', start the copy with an isolated data folder, and read standard output and error as one log stream. Each plan step waits for its marker within its own limit. A timeout is 'timeout', or 'process-still-alive' when a system error dialog is open (on Windows the runner looks for a dialog window of the game's process tree) or the log already matched the error pattern. Exit while waiting is 'process-exited' and names the step. After the last step the runner takes a screenshot and kills the whole process tree (process group on Unix, taskkill /T on Windows). Error lines fail the run even with exit code 0. The schemas are embedded from internal/schemas and checked by a small in-repo validator, because no dependency is allowed.

## Consequences

The logic is testable with a fake game on any platform. The game must write markers to a log that reaches standard output, for example Unity's -logFile -. The dialog heuristic can misclassify a game that hangs after logging an error, and the error pattern is configurable. Screen capture and Windows tree kill are verified only on Windows. The validator supports only the schema subset the two contracts use.
