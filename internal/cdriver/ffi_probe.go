package cdriver

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/0disoft/fairyc/internal/target"
)

// CheckFFIHeader stages a bounded header snapshot and checks declarations only.
// Keep quoted includes relative to the original header directory.
func CheckFFIHeader(ctx context.Context, header []byte, includeDir, probe string) error {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return fmt.Errorf("ffi-check requires Linux AMD64 GCC")
	}
	tc, err := Resolve(target.X8664LinuxGNU, "gcc")
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "fairyc-ffi-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "adapter.h"), header, 0600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "probe.c"), []byte(probe), 0600); err != nil {
		return err
	}
	bounded, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	return runPartitionCommand(bounded, tc.Path, dir, "-std=c11", "-Werror=strict-prototypes", "-fsyntax-only", "-iquote", includeDir, "probe.c")
}
