// Command smoke runs the build-smoke-runner commands: run and manifest.
package main

import (
	"os"

	bsr "github.com/Trysac/u815-build-smoke-runner"
)

func main() {
	os.Exit(bsr.Main(os.Args[1:], os.Stdout, os.Stderr))
}
