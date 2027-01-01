# Testing

## Running

```sh
go test -cover .
```

## What the tests cover

The tests use a small fake game, a copy of the test binary, that reproduces the three failures the tool checks for: a step that never reaches its marker, a process that closes early, and a log that contains errors while the exit code is 0. They check that a run that ends, passing or not, leaves no child process running (`no-orphan-process`), and that the manifest output validates against the `build-manifest.v1` schema.

The real Unity test build is a separate level 2 check that has not been run.

## Policy

- Statement coverage of the library must stay at or above 85 %.
- Tests live in package `buildsmokerunner_test` and exercise the public API.
- Assertions check return values, returned errors (with `errors.Is`), and their messages.
- Examples in the package documentation are runnable `Example` functions, which `go test` verifies through their `// Output:` comments.
- Tests that only search the source text for literal strings are not used.
- Tests are deterministic: no network, no dependence on test order.

## Layout

Each `<file>_test.go` sits next to the file it tests. Fixtures go in `testdata/`.
