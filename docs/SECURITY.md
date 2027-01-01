# Security notes

## Threat model

`build-smoke-runner` starts a game build supplied by the user and reads the build, the plan, and the save folder. It has no network access and no secrets handling.

### Defended

- **Deletion of user files**: only the temporary copy of the build is deleted. Assets, scenes, and save files are never deleted. The real save folder is only read.
- **Save data**: when the game does not isolate its save data, the save folder is copied to `save-backup` in the output folder before the run and is never overwritten.
- **Local paths in output**: output paths are relative to the checked root, and local absolute roots in log lines or errors are replaced by `<run>`.
- **Unbounded input**: plan size, step count, argument count, time limits, log line length, and file counts are capped (see the limits in [ARCHITECTURE.md](ARCHITECTURE.md)).
- **Orphan processes**: after the run, the whole process tree is killed, whether the run passed or failed.
- **Invalid manifest paths**: the `build-manifest.v1` file paths must be relative, with `/` separators, and must not contain `..` or drive letters.

### Not defended

- **The game itself**: the build is executed with the privileges of the user running the tool. A malicious or compromised build can do anything the user can do. The tool does not sandbox the game.
- **Shared save data when isolation is off**: with `isolation: false`, the game writes to the real save folder. The backup is a copy, not a guarantee of recovery.
- **Windows behaviour not yet run**: the process-tree kill (`taskkill /T`) and screen capture are compiled on Windows but have not been run. A real Unity or Unreal build has not been tested.
- **Log content**: the tool does not filter or sanitise the log contents it prints in the report beyond replacing local roots and limiting line counts.

## Supply chain

The module has no dependencies beyond the Go standard library, so `go.sum` has no third-party entries to verify.

To report a vulnerability, see [SECURITY.md](../SECURITY.md) in the repository root.
