package cdriver

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

// Accept the packaged Debian GCC driver, or a relocation launcher whose
// only effect is selecting the matching driver and a fixed -B directory.
var gccLauncher = regexp.MustCompile(`^#!/bin/sh
exec "\$HOME/[a-zA-Z0-9_./-]+/x86_64-linux-gnu-gcc-[0-9]+" -B"\$HOME/[a-zA-Z0-9_./-]+/" "\$@"
?$`)

func eligibleFinalGCC(path string) bool { return gccCacheIssue(path) == nil }

func gccCacheIssue(path string) *FinalCacheIssue {
	for _, name := range []string{"CPATH", "C_INCLUDE_PATH", "CPLUS_INCLUDE_PATH", "OBJC_INCLUDE_PATH", "GCC_EXEC_PREFIX", "COMPILER_PATH", "LIBRARY_PATH", "LD_PRELOAD", "LD_LIBRARY_PATH", "LD_AUDIT", "DEPENDENCIES_OUTPUT", "SUNPRO_DEPENDENCIES", "GCC_SPECS"} {
		if _, set := os.LookupEnv(name); set {
			return &FinalCacheIssue{"gcc_environment", "Review " + name + " in the build environment."}
		}
	}
	if systemGCCSnapshot(Toolchain{Name: "gcc", Path: path}, os.Environ()) {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1024 || !filepath.IsAbs(os.Getenv("HOME")) {
		return &FinalCacheIssue{"gcc_driver_unsupported", "Use the packaged system GCC or a supported relocation launcher."}
	}
	data, err := os.ReadFile(path)
	if err != nil || !gccLauncher.Match(data) {
		return &FinalCacheIssue{"gcc_launcher_unsupported", "Check the GCC wrapper or use the packaged system GCC."}
	}
	return nil
}

// Kernel change time catches in-place writes even after restoring mtime.
// Track directory identity too, including absent include search directories.
func finalSignature(paths []string) ([32]byte, bool) {
	if len(paths) == 0 || len(paths) > 1024 {
		return [32]byte{}, false
	}
	h := sha256.New()
	// Bound reads independently of record size. System header edits need
	// content identity even on filesystems with coarse timestamp resolution.
	var buffer []byte
	remaining := int64(16 << 20)
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			return [32]byte{}, false
		}
		var st syscall.Stat_t
		err := syscall.Stat(path, &st)
		if err == syscall.ENOENT {
			fmt.Fprintf(h, "%q missing\n", path)
			continue
		}
		if err != nil {
			return [32]byte{}, false
		}
		if strings.HasSuffix(path, ".h") {
			if st.Mode&syscall.S_IFMT != syscall.S_IFREG || st.Size > remaining {
				return [32]byte{}, false
			}
			file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
			if err != nil {
				return [32]byte{}, false
			}
			if buffer == nil {
				buffer = make([]byte, 32<<10)
			}
			n, err := io.CopyBuffer(h, io.LimitReader(file, st.Size+1), buffer)
			file.Close()
			if err != nil || n != st.Size {
				return [32]byte{}, false
			}
			remaining -= n
		}
		fmt.Fprintf(h, "%q %d %d %d %d %d %d\n", path, st.Dev, st.Ino, st.Size, st.Mode, st.Ctim.Sec, st.Ctim.Nsec)
	}
	var digest [32]byte
	copy(digest[:], h.Sum(nil))
	return digest, true
}
