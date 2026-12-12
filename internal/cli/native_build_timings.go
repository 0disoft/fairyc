package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/target"
)

type nativeBuildTimingsReport struct {
	Schema    string    `json:"schema"`
	Target    target.ID `json:"target"`
	Compiler  string    `json:"compiler"`
	Profile   string    `json:"profile"`
	ElapsedNS int64     `json:"elapsed_ns"`
	cdriver.NativeBuildObservations
	Build   *buildPhases              `json:"build,omitempty"`
	Failure *nativeBuildTimingFailure `json:"failure,omitempty"`
}

type nativeBuildTimingFailure struct {
	Stage  string `json:"stage"`
	Reason string `json:"reason"`
}

func describeBuildTimingFailure(stage string, cause error) *nativeBuildTimingFailure {
	var toolStep *cdriver.BuildStepError
	if errors.As(cause, &toolStep) {
		stage = toolStep.Step
	}
	reason := "error"
	switch {
	case errors.Is(cause, context.DeadlineExceeded):
		reason = "timeout"
	case errors.Is(cause, context.Canceled):
		reason = "canceled"
	}
	return &nativeBuildTimingFailure{Stage: stage, Reason: reason}
}

func (report nativeBuildTimingsReport) write(stderr io.Writer, started time.Time, metrics *cdriver.NativeBuildMetrics) error {
	report.ElapsedNS = time.Since(started).Nanoseconds()
	report.NativeBuildObservations = metrics.Observations()
	return json.NewEncoder(stderr).Encode(report)
}

// Wall times for the stable CLI, separate from overlapping native tool work.
type buildPhases struct {
	MIRPolicy string `json:"mir_policy,omitempty"`
	Workspace int64  `json:"workspace_ns"`
	Verify    int64  `json:"verification_ns"`
	Frontend  int64  `json:"frontend_ns"`
	Emission  int64  `json:"emission_ns"`
	Artifact  string `json:"artifact"`
}
