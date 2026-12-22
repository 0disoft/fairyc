package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const trainingDir = "build/fairyc-profile"

type trainingResult struct {
	StrictEvaluation                                            *trainingDecision
	EvaluationBaselineNs, EvaluationTrainedNs                   [][]int64
	Schema, Target, Compiler, CompilerSHA256, PlanSHA256, Clang string
	CPU                                                         []string
	Sources                                                     map[string]string
	HeldOut                                                     bool
	ApplyProfile                                                *bool
	ProfileSHA256                                               string
	DispatchMinBytes                                            int
	FunctionFloors, VariantFloors                               map[string]int
}

func loadTraining(root string) (trainingResult, error) {
	return loadTrainingDir(filepath.Join(root, trainingDir))
}
func loadTrainingDir(dir string) (trainingResult, error) {
	var r trainingResult
	f, e := os.Open(filepath.Join(dir, "report.json"))
	if e != nil {
		return r, e
	}
	defer f.Close()
	e = json.NewDecoder(io.LimitReader(f, 8<<20)).Decode(&r)
	if e == nil && len(r.ProfileSHA256) != 64 {
		e = fmt.Errorf("invalid training report")
	}
	return r, e
}
func trainingCommand(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	const usage = "profile train --plan FILE [--output DIR] | verify [--plan FILE] [--output DIR] | report [--output DIR]"
	action := args[0]
	var plan, dest string
	for args = args[1:]; len(args) > 0; args = args[2:] {
		if len(args) < 2 || !filepath.IsLocal(args[1]) {
			return invocationError(stderr, usage)
		}
		switch {
		case args[0] == "--plan" && plan == "" && action != "report":
			plan = args[1]
		case args[0] == "--output" && dest == "":
			dest = filepath.Clean(args[1])
		default:
			return invocationError(stderr, usage)
		}
	}
	if dest == "" {
		dest = trainingDir
	}
	if action == "train" && plan == "" {
		return invocationError(stderr, usage)
	}
	if action == "report" {
		data, err := os.ReadFile(filepath.Join(root, dest, "report.json"))
		if err != nil {
			return buildFailure(stderr, err)
		}
		if !json.Valid(data) {
			return buildFailure(stderr, fmt.Errorf("incomplete or invalid training report: %s", filepath.Join(dest, "report.json")))
		}
		if _, err = io.Copy(out, bytes.NewReader(data)); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	exe, err := os.Executable()
	if err != nil {
		return buildFailure(stderr, err)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if action == "train" {
		err = trainProfile(ctx, root, exe, plan, dest, stderr)
	} else {
		err = verifyLocalTraining(ctx, root, exe, dest, plan)
		if err == nil {
			if _, err = fmt.Fprintln(out, "training inputs match"); err != nil {
				return outputError(stderr)
			}
		}
	}
	if err != nil {
		return buildFailure(stderr, err)
	}
	return ExitSuccess
}
