package cdriver

import (
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/target"
)

func TestLinuxARM64ToolchainProbesTargetLibc(t *testing.T) {
	for _, tc := range []struct {
		name, triple, macros, failure string
	}{
		{"target glibc", "aarch64-linux-gnu", "#define __GLIBC__ 2\n#define __GLIBC_MINOR__ 43\n", ""},
		{"AMD64 compiler", "x86_64-linux-gnu", "", "expected aarch64-linux-gnu"},
		{"musl compiler", "aarch64-linux-musl", "", "expected aarch64-linux-gnu"},
		{"older target libc", "aarch64-linux-gnu", "#define __GLIBC__ 2\n#define __GLIBC_MINOR__ 38\n", "target glibc headers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := resolveLinuxARM64GCC("gcc", "aarch64-linux-gnu-", func(name string) (string, error) {
				if name != "aarch64-linux-gnu-gcc" {
					t.Fatalf("unexpected tool lookup %q", name)
				}
				return name, nil
			}, func(name string, args ...string) (string, error) {
				switch args[0] {
				case "-dumpmachine":
					return tc.triple, nil
				case "-dumpfullversion":
					return "15.2.0", nil
				case "-E":
					return tc.macros, nil
				default:
					t.Fatalf("unexpected tool probe %s %q", name, args)
					return "", nil
				}
			})
			if tc.failure != "" {
				if err == nil || !strings.Contains(err.Error(), tc.failure) {
					t.Fatalf("want %q, got %v", tc.failure, err)
				}
			} else if err != nil || result.Target != target.AArch64LinuxGNU || result.Libc != "glibc 2.43" {
				t.Fatalf("wrong ARM64 toolchain: %+v, %v", result, err)
			}
		})
	}
}
