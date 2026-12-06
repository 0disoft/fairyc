package cli

import (
	"errors"
	"io"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

// pipelineFailure handles propagated failures by ownership, never message text.
// Cache misses and optional cache-store failures are handled before this boundary.
func pipelineFailure(stderr io.Writer, err error) int {
	switch pipelineFailureCode(err) {
	case ExitBuildFailure:
		return buildFailure(stderr, err)
	case ExitSourceDiagnostics:
		code, _ := stableWorkspaceLoadFailure(stderr, err)
		return code
	case ExitPackageFailure:
		return packageFailure(stderr, err)
	default:
		return internalError(stderr)
	}
}

func pipelineFailureCode(err error) int {
	var compiled *compiler.Error
	var driver *cdriver.Error
	var loaded *workspaceloader.LoadError
	var cached *packagecache.Error
	switch {
	case errors.As(err, &compiled):
		return ExitInternalFailure
	case errors.As(err, &driver):
		return ExitBuildFailure
	case errors.As(err, &loaded):
		if workspaceSyntaxError(err) != nil {
			return ExitSourceDiagnostics
		}
		return ExitPackageFailure
	case errors.As(err, &cached):
		return ExitPackageFailure
	default:
		return ExitInternalFailure
	}
}
