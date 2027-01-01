# build-smoke-runner

[![Go Reference](https://pkg.go.dev/badge/github.com/Trysac/u815-build-smoke-runner.svg)](https://pkg.go.dev/github.com/Trysac/u815-build-smoke-runner)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![CI](https://github.com/Trysac/u815-build-smoke-runner/actions/workflows/ci.yml/badge.svg)](https://github.com/Trysac/u815-build-smoke-runner/actions/workflows/ci.yml)

Windows smoke runner that starts a copied game build from a long path with spaces, follows log markers per step, takes a screenshot, closes it and reports the result

## Problem

Describe in two or three sentences the concrete problem this utility solves, who hits it, and what
they do today without it. Replace this paragraph when the first real feature lands.

## Install

```sh
go get github.com/Trysac/u815-build-smoke-runner
```

Requires Go 1.23 or newer. No dependencies outside the standard library.

## Usage

```go
package main

import (
	"errors"
	"fmt"

	"github.com/Trysac/u815-build-smoke-runner"
)

func main() {
	// Normalize trims surrounding whitespace and lower-cases the text.
	out, _ := buildsmokerunner.Normalize("  Hello World ")
	fmt.Println(out) // -> "hello world"

	// Blank input is rejected explicitly instead of returning an empty string.
	if _, err := buildsmokerunner.Normalize("   "); errors.Is(err, buildsmokerunner.ErrBlank) {
		fmt.Println("rejected:", err)
	}
}
```

## Documentation

- [Architecture](docs/ARCHITECTURE.md) and [decisions](docs/decisions/)
- [Testing](docs/TESTING.md) and [security](docs/SECURITY.md)
- [Project record](docs/PROJECT.md) and [stack](docs/STACK.md)
- [Changelog](CHANGELOG.md) and [contributing guide](CONTRIBUTING.md)

## How to verify

Run `make ci` from the repository root. It runs the same gate as the factory and CI, and it must pass before a pull request.

## License

[MIT](LICENSE) (c) 2027 Miguel Gomez
