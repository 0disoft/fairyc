package cdriver

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

// SnapshotProfile keeps cache identity and clang input tied to the same bytes.
func (o *LLVMOptions) SnapshotProfile() error {
	if o.ProfileUse == "" || o.profile != nil {
		return nil
	}
	data, err := readArtifact(o.ProfileUse)
	if err != nil {
		return fmt.Errorf("PGO profile: %w", err)
	}
	if len(data) == 0 {
		return fmt.Errorf("empty PGO profile")
	}
	o.profile = data
	return nil
}
func InspectProfile(ctx context.Context, path string) (string, error) {
	return runBoundedContext(ctx, commandTimeout, "llvm-profdata", "show", path)
}
func MergeProfiles(ctx context.Context, inputs []string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "fairyc-profile-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "merged.profdata")
	args := append([]string{"merge", "-o", path}, inputs...)
	if _, err = runBoundedContext(ctx, commandTimeout, "llvm-profdata", args...); err != nil {
		return nil, err
	}
	return readArtifact(path)
}

func (o LLVMOptions) ProfileDigest() string { return fmt.Sprintf("%x", sha256.Sum256(o.profile)) }
