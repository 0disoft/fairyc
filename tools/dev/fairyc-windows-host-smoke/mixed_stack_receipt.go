package main

import (
	"encoding/json"
	"fmt"
	"github.com/0disoft/fairyc/internal/mixedstack"
	"os"
	"strconv"
	"strings"
)

const mixedStackSchema = "fairyc.windows-mixed-stack/v1"

type mixedStackEvent = mixedstack.Event

func parseMixedStackTrace(output string) ([]mixedStackEvent, error) {
	var events []mixedStackEvent
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] != "FY_MIXED" || len(events) >= 8 {
			return nil, fmt.Errorf("invalid mixed-stack trace line %q", line)
		}
		event := mixedStackEvent{Kind: fields[1]}
		for _, field := range fields[2:] {
			value, err := strconv.ParseInt(field, 10, 64)
			if err != nil {
				return nil, err
			}
			event.Values = append(event.Values, value)
		}
		events = append(events, event)
	}
	return events, nil
}

func validateMixedStackObservation(row mixedStackObservation) error { return mixedstack.Validate(row) }

// Shared by the native test and the existing CI smoke: no second native run.
func writeMixedStackEvidence(rows []mixedStackObservation) error {
	if err := mixedstack.ValidateMatrix(rows); err != nil {
		return err
	}
	path := os.Getenv("FAIRYC_MIXED_STACK_EVIDENCE")
	if path == "" {
		return nil
	}
	data, err := json.MarshalIndent(struct {
		Schema         string                  `json:"schema"`
		SourceRevision string                  `json:"sourceRevision"`
		Passed         bool                    `json:"passed"`
		Rows           []mixedStackObservation `json:"rows"`
	}{mixedStackSchema, os.Getenv("FAIRYC_SOURCE_REVISION"), true, rows}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0600)
}
