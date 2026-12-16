package cli

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

//go:embed training.py
var trainingScript string

const trainingDir = "build/fairyc-profile"

type trainingResult struct {
	Schema, Target, Compiler, CompilerSHA256, PlanSHA256, Clang string
	CPU                                                         []string
	Sources                                                     map[string]string
	ApplyProfile                                                *bool
	ProfileSHA256                                               string
	DispatchMinBytes                                            int
	FunctionFloors                                              map[string]int
}

func loadTraining(root string) (trainingResult, error) {
	var r trainingResult
	f, e := os.Open(filepath.Join(root, trainingDir, "report.json"))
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
	train := args[0] == "train"
	if train && (len(args) != 3 || args[1] != "--plan" || !filepath.IsLocal(args[2])) || !train && len(args) != 1 {
		return invocationError(stderr, "profile train --plan FILE | verify | report")
	}
	if args[0] == "report" {
		f, err := os.Open(filepath.Join(root, trainingDir, "report.json"))
		if err != nil {
			return buildFailure(stderr, err)
		}
		defer f.Close()
		if _, err = io.Copy(out, f); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	exe, err := os.Executable()
	if err != nil {
		return buildFailure(stderr, err)
	}
	if !train {
		if handled, e := verifyLocalTraining(ctx, root, exe); handled {
			if e != nil {
				return buildFailure(stderr, e)
			}
			if _, e = fmt.Fprintln(out, "training inputs match"); e != nil {
				return outputError(stderr)
			}
			return ExitSuccess
		}
	}
	argv := []string{"-I", "-c", trainingScript, "--compiler", exe, "--output", trainingDir}
	if train {
		if err = os.MkdirAll(filepath.Join(root, "build"), 0755); err != nil {
			return buildFailure(stderr, err)
		}
		argv = append(argv, "--plan="+args[2])
	} else {
		argv = append(argv, "--verify", "--plan", filepath.Join(trainingDir, "plan.json"))
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", argv...)
	cmd.Dir = root
	cmd.Stdout = out
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return buildFailure(stderr, err)
	}
	return ExitSuccess
}
