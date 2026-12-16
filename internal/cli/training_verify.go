package cli

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"maps"

	"os"

	"path/filepath"
	"slices"
)

func trainingHash(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return fmt.Sprintf("%x", h.Sum(nil)), e
}

func verifyLocalTraining(ctx context.Context, root, exe string) (bool, error) {
	dir := filepath.Join(root, trainingDir)
	r, e := loadTraining(root)
	if e != nil {
		return true, e
	}
	if r.Schema == "fairyc.training/v1" {
		return false, nil
	}
	if r.Schema != "fairyc.training/v2" {
		return true, fmt.Errorf("unknown training schema")
	}
	current, e := trainingInputs(ctx, root, exe, filepath.Join(dir, "plan.json"))
	if e != nil {
		return true, e
	}
	hash, e := trainingHash(filepath.Join(dir, "train.profdata"))
	if e != nil {
		return true, e
	}
	if hash != r.ProfileSHA256 || current["target"] != r.Target || current["compiler"] != r.Compiler || current["compilerSHA256"] != r.CompilerSHA256 || current["clang"] != r.Clang || current["planSHA256"] != r.PlanSHA256 || !maps.Equal(current["sources"].(map[string]string), r.Sources) || !slices.Equal(current["cpu"].([]string), r.CPU) {
		return true, fmt.Errorf("training inputs changed")
	}
	return true, nil
}
