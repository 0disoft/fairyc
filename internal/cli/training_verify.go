package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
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

func verifyLocalTraining(ctx context.Context, root, exe, dest, plan string) error {
	dir := filepath.Join(root, dest)
	r, e := loadTrainingDir(dir)
	if e != nil {
		return e
	}
	if r.Schema != "fairyc.training/v1" && r.Schema != "fairyc.training/v2" {
		return fmt.Errorf("unknown training schema")
	}
	saved := filepath.Join(dir, "plan.json")
	current, e := trainingInputs(ctx, root, exe, saved)
	if e != nil {
		return e
	}
	for name := range r.FunctionFloors {
		if strings.Contains(name, "@") {
			return fmt.Errorf("unexpected variant in function floors")
		}
	}
	if plan != "" || r.Schema == "fairyc.training/v1" || len(r.VariantFloors) > 0 {
		spec, canonical, e := readTrainingPlan(saved)
		if e != nil {
			return e
		}
		if len(r.VariantFloors) > 0 {
			if !r.HeldOut || r.ApplyProfile == nil || r.Schema != "fairyc.training/v2" {
				return fmt.Errorf("missing variant evaluation")
			}
			for key, n := range r.VariantFloors {
				if !slices.Contains(spec.VariantFloors[key], n) {
					return fmt.Errorf("variant floor outside training plan: %s", key)
				}
			}
		}
		if plan != "" {
			_, external, e := readTrainingPlan(filepath.Join(root, plan))
			if e != nil {
				return e
			}
			if !bytes.Equal(external, canonical) {
				return fmt.Errorf("training inputs changed: planSHA256")
			}
		}
		if r.Schema == "fairyc.training/v1" {
			current["planSHA256"] = fmt.Sprintf("%x", sha256.Sum256(canonical))
		}
	}
	hash, e := trainingHash(filepath.Join(dir, "train.profdata"))
	if e != nil {
		return e
	}
	if hash != r.ProfileSHA256 {
		return fmt.Errorf("training inputs changed: profileSHA256")
	}
	for k, v := range map[string]any{"target": r.Target, "compiler": r.Compiler, "compilerSHA256": r.CompilerSHA256, "clang": r.Clang, "planSHA256": r.PlanSHA256, "sources": r.Sources, "cpu": r.CPU} {
		if !reflect.DeepEqual(current[k], v) {
			return fmt.Errorf("training inputs changed: %s", k)
		}
	}
	return nil
}
