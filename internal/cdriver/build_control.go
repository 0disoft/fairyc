package cdriver

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// NativeBuildControl governs compiler and linker work. Zero durations keep
// the target's existing deadline policy. It does not govern program execution.
type NativeBuildControl struct {
	workerLimit    int
	Lock           *NativeLock
	Final          *FinalBuild
	Context        context.Context
	CompileTimeout time.Duration
	LinkTimeout    time.Duration
}

const MaxNativeBuildTimeout = 10 * time.Minute

func (control NativeBuildControl) validate() error {
	if control.CompileTimeout < 0 || control.CompileTimeout > MaxNativeBuildTimeout ||
		control.LinkTimeout < 0 || control.LinkTimeout > MaxNativeBuildTimeout {
		return fmt.Errorf("native compile and link limits must be in (0,10m] when set")
	}
	return control.context().Err()
}

func (control NativeBuildControl) context() context.Context {
	if control.Context == nil {
		return context.Background()
	}
	return control.Context
}

func (control NativeBuildControl) explicitLimits() bool {
	return control.CompileTimeout != 0 || control.LinkTimeout != 0
}

func buildTimeout(override, fallback time.Duration) time.Duration {
	if override != 0 {
		return override
	}
	return fallback
}

// BuildStepError reports which tool invocation failed without adding a host
// staging path to its diagnostic. The original cause remains inspectable.
type BuildStepError struct {
	Step, Unit string
	Err        error
	directory  string
}

func (err *BuildStepError) Error() string {
	label := err.Step
	if err.Unit != "" {
		label += " " + err.Unit
	}
	message := err.Err.Error()
	if err.directory != "" {
		message = strings.ReplaceAll(message, err.directory, "<temporary>")
	}
	return label + ": " + message
}

func (err *BuildStepError) Unwrap() error { return err.Err }

func buildStep(step, unit, directory string, err error) error {
	if err == nil {
		return nil
	}
	return &BuildStepError{Step: step, Unit: unit, Err: err, directory: directory}
}

func buildInterrupted(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

func runNativeBuildStep(control NativeBuildControl, stage, compiler, directory, input string, args ...string) error {
	limit := control.CompileTimeout
	if stage == "link" || stage == "archive" {
		limit = control.LinkTimeout
	}
	ctx, cancel := context.WithTimeout(control.context(), buildTimeout(limit, commandTimeout))
	defer cancel()
	return buildStep(stage, input, directory, runNativePartitionCommand(ctx, stage, compiler, directory, nil, args...))
}
