package cdriver

import (
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/target"
)

func resolveLinuxARM64Native(name string) (NativeToolchain, error) {
	toolchain, err := Resolve(target.AArch64LinuxGNU, name)
	if err != nil {
		return nil, err
	}
	return linuxNativeToolchain{toolchain: toolchain}, nil
}

func resolveLinuxARM64Toolchain(name string) (Toolchain, error) {
	support, _ := target.LookupNativeSupport(target.AArch64LinuxGNU)
	host := target.Host{OS: runtime.GOOS, Arch: runtime.GOARCH}
	if !support.CanBuildFrom(host) {
		return Toolchain{}, fmt.Errorf("ARM64 preview builds require linux/arm64 or linux/amd64")
	}
	prefix := ""
	if !support.CanRunOn(host) {
		prefix = "aarch64-linux-gnu-"
	}
	return resolveLinuxARM64GCC(name, prefix, exec.LookPath, runBounded)
}

func resolveLinuxARM64GCC(name, prefix string, lookPath func(string) (string, error), run func(string, ...string) (string, error)) (Toolchain, error) {
	if name != "gcc" {
		return Toolchain{}, fmt.Errorf("ARM64 preview requires explicit --cc gcc")
	}
	command := prefix + "gcc"
	path, err := lookPath(command)
	if err != nil {
		return Toolchain{}, fmt.Errorf("resolve %s on PATH: %w", command, err)
	}
	triple, err := run(path, "-dumpmachine")
	if err != nil {
		return Toolchain{}, fmt.Errorf("probe ARM64 GCC target: %w", err)
	}
	if strings.TrimSpace(triple) != string(target.AArch64LinuxGNU) {
		return Toolchain{}, fmt.Errorf("ARM64 GCC targets %q, expected aarch64-linux-gnu", strings.TrimSpace(triple))
	}
	version, err := run(path, "-dumpfullversion", "-dumpversion")
	if err != nil {
		return Toolchain{}, fmt.Errorf("probe ARM64 GCC version: %w", err)
	}
	version = strings.TrimSpace(version)
	match := linuxCompilerVersion.FindStringSubmatch(version)
	if len(match) == 0 {
		return Toolchain{}, fmt.Errorf("cannot identify ARM64 GCC version from %q", version)
	}
	major, err := strconv.Atoi(match[1])
	if err != nil || major < 13 {
		return Toolchain{}, fmt.Errorf("ARM64 preview requires GCC >= 13, found %q", version)
	}
	macros, err := run(path, "-E", "-dM", "-x", "c", "-include", "features.h", "/dev/null")
	if err != nil {
		return Toolchain{}, fmt.Errorf("probe ARM64 glibc headers: %w", err)
	}
	glibc := map[string]int{}
	for _, line := range strings.Split(macros, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[0] != "#define" || fields[1] != "__GLIBC__" && fields[1] != "__GLIBC_MINOR__" {
			continue
		}
		value, err := strconv.Atoi(fields[2])
		if err == nil && value >= 0 {
			glibc[fields[1]] = value
		}
	}
	libcMajor, libcMinor := glibc["__GLIBC__"], glibc["__GLIBC_MINOR__"]
	if _, ok := glibc["__GLIBC_MINOR__"]; !ok || libcMajor < 2 || libcMajor == 2 && libcMinor < 39 {
		return Toolchain{}, fmt.Errorf("ARM64 preview requires target glibc headers >= 2.39")
	}
	return Toolchain{Target: target.AArch64LinuxGNU, Name: name, Path: path, Version: "gcc " + version, Libc: fmt.Sprintf("glibc %d.%d", libcMajor, libcMinor)}, nil
}
