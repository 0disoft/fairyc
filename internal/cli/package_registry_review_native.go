package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/packagesource"
	"github.com/0disoft/fairyc/internal/windowsbuild"
)

type registryReviewNativeInput struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type registryReviewNativeFile struct {
	evidence registryReviewNativeInput
	data     []byte
}

func loadRegistryReviewNativeInputs(ctx context.Context, root *os.Root, verified bool) ([]registryReviewNativeFile, error) {
	policy := nativeinput.LoadOptions{Context: ctx}
	linux, err := linuxbuild.LoadRoot(root, policy)
	if err != nil {
		return nil, err
	}
	windows, err := windowsbuild.LoadRoot(root, policy)
	if err != nil {
		return nil, err
	}
	files := make(map[string]registryReviewNativeFile)
	var snapshots []nativeinput.Snapshot
	if linux != nil {
		snapshots = append(snapshots, linux.Snapshot)
	}
	if windows != nil {
		snapshots = append(snapshots, windows.Snapshot)
	}
	for _, snapshot := range snapshots {
		for _, input := range snapshot.Files() {
			if err := addRegistryReviewNativeFile(files, input); err != nil {
				return nil, err
			}
		}
	}
	if verified {
		closure, err := nativeinput.LoadClosure(root, policy)
		if err != nil {
			return nil, err
		}
		if windows != nil {
			if err := closure.ValidateResources(windows.RCInputs); err != nil {
				return nil, err
			}
		}
		if err := addRegistryReviewNativeFile(files, closure.Manifest); err != nil {
			return nil, err
		}
		for _, input := range closure.Files {
			if err := addRegistryReviewNativeFile(files, input); err != nil {
				return nil, err
			}
		}
	}
	snapshot := make([]registryReviewNativeFile, 0, len(files))
	for _, file := range files {
		snapshot = append(snapshot, file)
	}
	slices.SortFunc(snapshot, func(a, b registryReviewNativeFile) int {
		return strings.Compare(a.evidence.Path, b.evidence.Path)
	})
	return snapshot, nil
}

func addRegistryReviewNativeFile(files map[string]registryReviewNativeFile, input nativeinput.File) error {
	for _, component := range strings.Split(input.Name, "/") {
		if err := validatePortablePathComponent("native review input", component); err != nil {
			return err
		}
	}
	key := strings.ToLower(input.Name)
	if previous, found := files[key]; found {
		if previous.evidence.Path != input.Name || !bytes.Equal(previous.data, input.Data) {
			return fmt.Errorf("native review inputs disagree on portable path %q", input.Name)
		}
		return nil
	}
	files[key] = registryReviewNativeFile{
		evidence: registryReviewNativeInput{Path: input.Name, SHA256: input.SHA256()},
		data:     input.Data,
	}
	return nil
}

func nativeReviewEvidence(snapshot []registryReviewNativeFile) []registryReviewNativeInput {
	evidence := make([]registryReviewNativeInput, 0, len(snapshot))
	for _, file := range snapshot {
		evidence = append(evidence, file.evidence)
	}
	return evidence
}

func checkLegacyReviewNativeInputs(original *os.Root) error {
	for _, name := range []string{linuxbuild.FileName, windowsbuild.FileName} {
		if _, err := original.Lstat(name); err == nil {
			return fmt.Errorf("v1 review workspace cannot publish native project inputs from %s", name)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func stageRegistryReviewNativeInputs(ctx context.Context, stage *os.Root, snapshot []registryReviewNativeFile, plan packagesource.Plan) error {
	for _, file := range snapshot {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := file.evidence.Path
		if reviewPathsOverlap(name, packagesource.CachePath) {
			return fmt.Errorf("native review input %q overlaps the archive cache", name)
		}
		for _, pin := range plan.Packages {
			if reviewPathsOverlap(name, pin.Path) {
				return fmt.Errorf("native review input %q overlaps pinned package %q", name, pin.Path)
			}
		}
		if err := stage.MkdirAll(path.Dir(name), 0o700); err != nil {
			return err
		}
		f, err := stage.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return fmt.Errorf("stage native review input %q: %w", name, err)
		}
		_, err = f.Write(file.data)
		if err := errors.Join(err, f.Close()); err != nil {
			return fmt.Errorf("stage native review input %q: %w", name, err)
		}
	}
	return nil
}
