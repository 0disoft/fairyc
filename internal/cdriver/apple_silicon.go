package cdriver

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/target"
)

const appleSiliconCompilerTarget = "arm64-apple-macos14.0"

type appleSiliconToolchain struct {
	toolchain Toolchain
	sdk       string
}

func resolveAppleSilicon(name string) (NativeToolchain, error) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return nil, fmt.Errorf("Apple Silicon preview builds require darwin/arm64")
	}
	if name != "" && name != "clang" {
		return nil, fmt.Errorf("Apple Silicon preview requires --cc clang")
	}
	clang, err := findMacOSTool("clang")
	if err != nil {
		return nil, err
	}
	version, err := runBounded(clang, "--version")
	if err != nil {
		return nil, fmt.Errorf("query Apple Clang version: %w", err)
	}
	triple, err := runBounded(clang, "-dumpmachine")
	if err != nil {
		return nil, fmt.Errorf("query Apple Clang target: %w", err)
	}
	version, err = validateAppleClang(version, triple)
	if err != nil {
		return nil, err
	}
	sdk, err := runBounded("/usr/bin/xcrun", "--sdk", "macosx", "--show-sdk-path")
	if err != nil {
		return nil, fmt.Errorf("resolve macOS SDK: %w", err)
	}
	sdk = strings.TrimSpace(sdk)
	if !filepath.IsAbs(sdk) {
		return nil, fmt.Errorf("xcrun did not return an absolute macOS SDK path")
	}
	return appleSiliconToolchain{toolchain: Toolchain{
		Target: target.AArch64AppleDarwin, Name: "clang", Path: clang, Version: version,
	}, sdk: sdk}, nil
}

func validateAppleClang(version, machine string) (string, error) {
	line, _, _ := strings.Cut(version, "\n")
	number, found := strings.CutPrefix(strings.TrimSpace(line), "Apple clang version ")
	major, _, _ := strings.Cut(number, ".")
	value, err := strconv.Atoi(major)
	if !found || err != nil || value < 15 {
		return "", fmt.Errorf("Apple Silicon preview requires Apple Clang 15 or newer")
	}
	machine = strings.TrimSpace(machine)
	if !strings.HasPrefix(machine, "arm64-apple-darwin") && !strings.HasPrefix(machine, "aarch64-apple-darwin") {
		return "", fmt.Errorf("Apple Clang targets %q, expected Apple Silicon", machine)
	}
	return strings.TrimSpace(line), nil
}

func findMacOSTool(name string) (string, error) {
	output, err := runBounded("/usr/bin/xcrun", "--sdk", "macosx", "--find", name)
	if err != nil {
		return "", fmt.Errorf("find %s with xcrun (install Xcode Command Line Tools): %w", name, err)
	}
	path := strings.TrimSpace(output)
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("xcrun did not return an absolute %s path", name)
	}
	return path, nil
}

func (tc appleSiliconToolchain) compile(control NativeBuildControl, profile Profile, directory, source, object string) error {
	return runNativeBuildStep(control, "compile", tc.toolchain.Path, directory, source, "-target", appleSiliconCompilerTarget,
		"-isysroot", tc.sdk, "-std=c11", "-Wall", "-Wextra", "-Werror", profile.optimizationFlag, "-c", source, "-o", object)
}

func (tc appleSiliconToolchain) Build(options NativeBuildOptions) (result NativeArtifact, err error) {
	defer func() { err = driverError(ErrorBuild, "Build", err) }()
	if err := options.Control.validate(); err != nil {
		return result, err
	}
	if options.Profile != LowProfile && options.Profile != OptimizedProfile {
		return result, fmt.Errorf("unsupported C profile")
	}
	if options.Windows != nil || options.Linux != nil || options.Partitions != nil || options.UnitSource == "" || options.RuntimeSource == "" {
		return result, fmt.Errorf("Apple Silicon preview requires one generated C11 unit and the scalar runtime")
	}
	directory, err := os.MkdirTemp("", "fairyc-darwin-build-")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(directory)
	for _, unit := range []struct{ name, source string }{{"unit", options.UnitSource}, {"runtime", options.RuntimeSource}} {
		if err := os.WriteFile(filepath.Join(directory, unit.name+".c"), []byte(unit.source), 0o600); err != nil {
			return result, err
		}
		if err := tc.compile(options.Control, options.Profile, directory, unit.name+".c", unit.name+".o"); err != nil {
			return result, err
		}
	}
	if err := runNativeBuildStep(options.Control, "link", tc.toolchain.Path, directory, "", "-target", appleSiliconCompilerTarget,
		"-isysroot", tc.sdk, "unit.o", "runtime.o", "-o", "program"); err != nil {
		return result, err
	}
	image, err := readArtifact(filepath.Join(directory, "program"))
	if err != nil {
		return result, err
	}
	if _, err := inspectAppleSiliconMachO(image, macho.TypeExec); err != nil {
		return result, err
	}
	return NativeArtifact{Artifact: Artifact{
		Bytes: image, Toolchain: tc.toolchain, Profile: options.Profile, ConsumerMode: C11ConsumerMode,
	}, TrapControl: options.TrapControl}, nil
}

func (tc appleSiliconToolchain) Execute(artifact NativeArtifact, options NativeExecutionOptions) (result NativeOutcome, err error) {
	defer func() { err = driverError(ErrorExecution, "Execute", err) }()
	if err := validateNativeArtifact(artifact, target.AArch64AppleDarwin); err != nil {
		return result, err
	}
	if artifact.ConsumerMode != C11ConsumerMode {
		return result, fmt.Errorf("Apple Silicon preview requires a C11 executable")
	}
	if _, err := inspectAppleSiliconMachO(artifact.Bytes, macho.TypeExec); err != nil {
		return result, err
	}
	if options.Timeout == 0 {
		options.Timeout = commandTimeout
	}
	if options.Timeout < 0 || options.Timeout > commandTimeout {
		return result, fmt.Errorf("Apple Silicon execution requires a timeout in (0, %s]", commandTimeout)
	}
	if options.Input == nil {
		options.Input = strings.NewReader("")
	}
	// The generated-only lane has no foreign calls or child-process API.
	run, err := executePOSIXNative(artifact.Bytes, options.Input, options.Arguments, options.WorkingDirectory, options.Timeout,
		"macOS", func(command *exec.Cmd) (error, error) { return command.Wait(), nil })
	if err != nil {
		return result, err
	}
	return finishNativeOutcome("macOS workspace", run.ExitCode, run.Stdout, run.Stderr, run.TrapControl, options)
}

func inspectAppleSiliconMachO(image []byte, kind macho.Type) (*macho.File, error) {
	if len(image) > maxArtifactBytes || len(image) < 32 {
		return nil, fmt.Errorf("invalid Apple Silicon Mach-O image size")
	}
	file, err := macho.NewFile(bytes.NewReader(image))
	if err != nil {
		return nil, fmt.Errorf("read Apple Silicon Mach-O: %w", err)
	}
	if file.Magic != macho.Magic64 || file.ByteOrder != binary.LittleEndian || file.Cpu != macho.CpuArm64 || file.SubCpu != 0 || file.Type != kind {
		return nil, fmt.Errorf("expected thin little-endian ARM64 Mach-O %s", kind)
	}
	// LC_BUILD_VERSION distinguishes macOS from iOS and other ARM64 Mach-O platforms.
	const buildVersion, macOS = 0x32, 1
	for _, load := range file.Loads {
		data := load.Raw()
		if binary.LittleEndian.Uint32(data) == buildVersion {
			if len(data) < 24 || binary.LittleEndian.Uint32(data[8:]) != macOS {
				return nil, fmt.Errorf("Mach-O image requires the macOS build platform")
			}
			return file, nil
		}
	}
	return nil, fmt.Errorf("Mach-O image lacks macOS build platform metadata")
}
