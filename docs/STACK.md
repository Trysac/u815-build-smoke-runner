# Stack

## Used

| Tool | Why |
|---|---|
| Go >= 1.23 | Oldest supported release line; one toolchain covers build, test, and format. |
| Go standard library only | The module declares no dependencies; no allowed dependency list entries are used. |
| gofmt and go vet | The canonical formatter and static checks. |
| go test (race detector, cover) | Built-in tests, runnable examples, race detection, and coverage. |

## Discarded

| Tool | Why not |
|---|---|
| golangci-lint | A large external tool; `go vet` is enough for a small library. |
| testify | The standard `testing` package keeps the module dependency-free. |
| Makefile or shell scripts for the gates | Not portable to Windows. |
