package cdriver

import (
	"debug/elf"
	"fmt"
	"io"
	"runtime"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/target"
)

// LinuxHostOutcome keeps the raw process status and the private trap receipt separate.
// Linux process status preserves only the low eight bits of an ordinary i32 return.
type LinuxHostOutcome struct {
	ExitCode     int32
	Stdout       string
	Stderr       string
	TrapCategory uint8
	TrapLocation *TrapLocation
	TrapControl  string
}

// ExecuteLinuxTarget runs one temporary Linux ELF with bounded time and output.
// fd 3 is reserved for the compiler-private bounded trap receipt.
func ExecuteLinuxTarget(artifact Artifact) (LinuxHostOutcome, error) {
	return ExecuteLinuxTargetWithOptions(artifact, LinuxExecutionOptions{Input: strings.NewReader(""), Timeout: commandTimeout})
}

// LinuxExecutionOptions keeps test isolation as the default working directory.
// Stable run explicitly selects the invoking workspace and forwards input/argv.
type LinuxExecutionOptions struct {
	Input            io.Reader
	Arguments        []string
	WorkingDirectory string
	Timeout          time.Duration
}

func ExecuteLinuxTargetWithOptions(artifact Artifact, options LinuxExecutionOptions) (LinuxHostOutcome, error) {
	if options.Input == nil || options.Timeout <= 0 || options.Timeout > commandTimeout {
		return LinuxHostOutcome{}, fmt.Errorf("Linux execution requires input and a timeout in (0, %s]", commandTimeout)
	}
	for _, argument := range options.Arguments {
		if strings.ContainsRune(argument, '\x00') {
			return LinuxHostOutcome{}, fmt.Errorf("Linux execution rejects NUL arguments")
		}
	}
	arm64 := artifact.Toolchain.Target == target.AArch64LinuxGNU
	support, _ := target.LookupNativeSupport(artifact.Toolchain.Target)
	if arm64 && !support.CanRunOn(target.Host{OS: runtime.GOOS, Arch: runtime.GOARCH}) {
		return LinuxHostOutcome{}, fmt.Errorf("ARM64 preview execution requires linux/arm64")
	}
	if !arm64 && (runtime.GOOS != "linux" || runtime.GOARCH != "amd64") {
		return LinuxHostOutcome{}, fmt.Errorf("Linux target execution requires linux/amd64, got %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	if artifact.Toolchain.Target != target.X8664LinuxGNU && !arm64 || artifact.ConsumerMode != C11ConsumerMode ||
		len(artifact.Bytes) < 4 || len(artifact.Bytes) > maxArtifactBytes || string(artifact.Bytes[:4]) != "\x7fELF" {
		return LinuxHostOutcome{}, fmt.Errorf("Linux target executable has invalid identity or image")
	}
	if arm64 {
		if err := inspectLinuxTargetELF(artifact.Toolchain.Target, artifact.Bytes, elf.ET_EXEC, elf.ET_DYN); err != nil {
			return LinuxHostOutcome{}, err
		}
	}
	outcome, err := executePOSIXNative(artifact.Bytes, options.Input, options.Arguments, options.WorkingDirectory, options.Timeout, "Linux", waitOwnedLinuxProcess)
	if err != nil {
		return LinuxHostOutcome{}, err
	}
	category, location, err := decodeTrapControl(outcome.ExitCode, outcome.TrapControl)
	if err != nil {
		return LinuxHostOutcome{}, fmt.Errorf("Linux executable produced invalid trap control data: %w", err)
	}
	return LinuxHostOutcome{ExitCode: outcome.ExitCode, Stdout: outcome.Stdout, Stderr: outcome.Stderr,
		TrapCategory: category, TrapLocation: location, TrapControl: outcome.TrapControl}, nil
}
