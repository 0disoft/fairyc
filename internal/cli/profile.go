package cli

import (
	"context"
	"github.com/0disoft/fairyc/internal/cdriver"
	"io"
	"os"
	"path/filepath"
)

func runProfile(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	if len(args) == 2 && args[0] == "inputs" && filepath.IsLocal(args[1]) {
		return reportTrainingInputs(ctx, root, args[1], out, stderr)
	}
	if len(args) > 0 && (args[0] == "train" || args[0] == "verify" || args[0] == "report") {
		return trainingCommand(ctx, args, root, out, stderr)
	}
	n := len(args)
	inspect := n == 2 && args[0] == "inspect"
	var dest string
	if !inspect {
		if n < 4 || args[0] != "merge" || args[n-2] != "--output" || !filepath.IsLocal(args[n-1]) || filepath.Ext(args[n-1]) != ".profdata" {
			return invocationError(stderr, "expected profile inspect <input> or profile merge <inputs> --output <file.profdata>")
		}
		dest = args[n-1]
		args = args[:n-2]
	}
	var inputs []string
	for _, p := range args[1:] {
		if !filepath.IsLocal(p) || (filepath.Ext(p) != ".profraw" && filepath.Ext(p) != ".profdata") {
			return invocationError(stderr, "expected local .profraw or .profdata")
		}
		path, err := filepath.Abs(filepath.Join(root, p))
		if err != nil {
			return buildFailure(stderr, err)
		}
		inputs = append(inputs, path)
	}
	if inspect {
		s, err := cdriver.InspectProfile(ctx, inputs[0])
		if err != nil {
			return buildFailure(stderr, err)
		}
		if _, err = io.WriteString(out, s); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	data, err := cdriver.MergeProfiles(ctx, inputs)
	if err != nil {
		return buildFailure(stderr, err)
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return buildFailure(stderr, err)
	}
	defer dir.Close()
	f, err := dir.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return buildFailure(stderr, err)
	}
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		dir.Remove(dest)
		return buildFailure(stderr, err)
	}
	return ExitSuccess
}
