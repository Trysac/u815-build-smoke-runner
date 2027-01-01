package buildsmokerunner

import (
	"errors"
	"fmt"
)

// CodeUsage is the code of a command-line usage error.
const CodeUsage = "usage"

// CodePlanMissing is the code used when no plan was given or the plan file does not exist.
const CodePlanMissing = "plan-missing"

// CodePlanInvalid is the code used when the plan cannot be read or violates its rules.
const CodePlanInvalid = "plan-invalid"

// CodeManifestInvalid is the code used for invalid manifest input or output.
const CodeManifestInvalid = "manifest-invalid"

// CodeEmptyInput is the code used when there is nothing to measure.
const CodeEmptyInput = "empty-input"

// CodeLimit is the code used when a size or count limit is exceeded.
const CodeLimit = "limit-exceeded"

// CodeIO is the code used for file-system failures.
const CodeIO = "io-error"

// CodeSchema is the code used when a document does not match its schema.
const CodeSchema = "schema-invalid"

// CodeScreenshot is the code used when screen capture is not available.
const CodeScreenshot = "screenshot-unsupported"

// Error is the single error type of the library. Code is stable and machine readable.
type Error struct {
	Code    string
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string { return e.Code + ": " + e.Message }

func newErr(code, format string, a ...any) *Error {
	return &Error{Code: code, Message: clip(fmt.Sprintf(format, a...), 200)}
}

// ExitCodeFor maps an error to a process exit code: 3 for empty input, otherwise 2.
func ExitCodeFor(err error) int {
	if err == nil {
		return 0
	}
	var e *Error
	if errors.As(err, &e) && e.Code == CodeEmptyInput {
		return 3
	}
	return 2
}

// CombineExitCodes merges the exit codes of a batch: 2 wins, then 3, then 1.
// An empty batch is 3, never a pass.
func CombineExitCodes(codes ...int) int {
	if len(codes) == 0 {
		return 3
	}
	has := map[int]bool{}
	for _, c := range codes {
		has[c] = true
	}
	switch {
	case has[2]:
		return 2
	case has[3]:
		return 3
	case has[1]:
		return 1
	}
	return 0
}
