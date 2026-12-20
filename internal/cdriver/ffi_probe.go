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
	id, err := HostNativeTarget()
	if err != nil {
		return err
	}
	return compileHeaderProbe(ctx, id, header, includeDir, probe, true)
}
func checkBindingProbe(ctx context.Context, id target.ID, path string, header []byte, probe string) error {
	return compileHeaderProbe(ctx, id, header, filepath.Dir(path), probe, false)
}
func compileHeaderProbe(ctx context.Context, id target.ID, header []byte, includeDir, probe string, strict bool) error {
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
	// Cross-target binding reviews must check the same ABI assertions as
	// native generation, using the triple selected for the Clang AST.
	if !strict {
		host, err := HostNativeTarget()
		if err != nil {
			return err
		}
		if id != host {
			return runPartitionCommand(bounded, "clang", dir, "--target="+string(id), "-std=c11", "-fsyntax-only", "-Werror=ignored-attributes", "-iquote", includeDir, "probe.c")
		}
	}
	if id == target.X8664WindowsMSVC && runtime.GOOS == "windows" {
		tc, err := ResolveWindowsHostMSVC()
		if err != nil {
			return err
		}
		env := replaceWindowsEnvironment(replaceWindowsEnvironment(tc.Environment, "CL", ""), "_CL_", "")
		return runWindowsProjectCompileCommand(bounded, tc.Path, env, dir, maxProcessOutput, commandTimeout, "/nologo", "/TC", "/std:c11", "/Zs", "/I"+includeDir, "probe.c")
	}
	if id == target.X8664LinuxGNU && runtime.GOOS == "linux" {
		tc, err := Resolve(id, "gcc")
		if err != nil {
			return err
		}
		flags := []string{"-std=c11", "-fsyntax-only", "-iquote", includeDir, "probe.c"}
		if strict {
			flags = append(flags, "-Werror=strict-prototypes")
		}
		return runPartitionCommand(bounded, tc.Path, dir, flags...)
	}
	if !strict && runtime.GOOS == "linux" && (id == target.AArch64LinuxGNU || id == target.RISCV64LinuxGNU) {
		return runPartitionCommand(bounded, "clang", dir, "-std=c11", "-fsyntax-only", "-iquote", includeDir, "probe.c")
	}
	return fmt.Errorf("native C verification unavailable for %s", id)
}
