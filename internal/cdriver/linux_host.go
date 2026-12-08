package cdriver

import (
	"context"
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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
	if arm64 && (runtime.GOOS != "linux" || runtime.GOARCH != "arm64") {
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
	temporaryRoot, err := os.MkdirTemp("", "fairyc-linux-run-")
	if err != nil {
		return LinuxHostOutcome{}, fmt.Errorf("create Linux execution temp root: %w", err)
	}
	defer os.RemoveAll(temporaryRoot)
	executablePath := filepath.Join(temporaryRoot, "program")
	if err := os.WriteFile(executablePath, artifact.Bytes, 0o700); err != nil {
		return LinuxHostOutcome{}, fmt.Errorf("materialize Linux executable: %w", err)
	}
	receiptRead, receiptWrite, err := os.Pipe()
	if err != nil {
		return LinuxHostOutcome{}, fmt.Errorf("create Linux trap channel: %w", err)
	}
	defer receiptRead.Close()
	defer receiptWrite.Close()
	ctx, cancel := context.WithTimeout(context.Background(), options.Timeout)
	defer cancel()
	command := exec.CommandContext(ctx, executablePath, options.Arguments...)
	configureToolCancellation(command)
	command.Dir = temporaryRoot
	if options.WorkingDirectory != "" {
		command.Dir = options.WorkingDirectory
	}
	command.Stdin = options.Input
	command.WaitDelay = time.Second
	command.ExtraFiles = []*os.File{receiptWrite}
	output := newBoundedProcessOutput(maxProcessOutput)
	command.Stdout = output.stdoutWriter()
	command.Stderr = output.stderrWriter()
	if err := command.Start(); err != nil {
		return LinuxHostOutcome{}, fmt.Errorf("start Linux executable: %w", err)
	}
	if err := receiptWrite.Close(); err != nil {
		cancelErr := command.Cancel()
		waitErr := command.Wait()
		return LinuxHostOutcome{}, errors.Join(fmt.Errorf("close parent trap channel: %w", err), cancelErr, waitErr)
	}
	runErr, cleanupErr := waitOwnedLinuxProcess(command)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return LinuxHostOutcome{}, fmt.Errorf("Linux executable exceeded %s: %w", options.Timeout, errors.Join(ctx.Err(), cleanupErr))
	}
	if cleanupErr != nil {
		return LinuxHostOutcome{}, fmt.Errorf("clean up owned Linux process group: %w", cleanupErr)
	}
	stdout, stderr, truncated := output.values()
	if truncated {
		return LinuxHostOutcome{}, fmt.Errorf("Linux executable exceeded %d output bytes", maxProcessOutput)
	}
	exitCode := 0
	if runErr != nil {
		var exitError *exec.ExitError
		if !errors.As(runErr, &exitError) || exitError.ExitCode() < 0 {
			return LinuxHostOutcome{}, fmt.Errorf("execute Linux artifact: %w", runErr)
		}
		exitCode = exitError.ExitCode()
	}
	if err := receiptRead.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		return LinuxHostOutcome{}, fmt.Errorf("bound Linux trap channel: %w", err)
	}
	receipt, err := io.ReadAll(io.LimitReader(receiptRead, maxTrapControlBytes+1))
	if err != nil {
		return LinuxHostOutcome{}, fmt.Errorf("read Linux trap channel: %w", err)
	}
	category, location, err := decodeTrapControl(int32(exitCode), string(receipt))
	if err != nil {
		return LinuxHostOutcome{}, fmt.Errorf("Linux executable produced invalid trap control data: %w", err)
	}
	return LinuxHostOutcome{ExitCode: int32(exitCode), Stdout: stdout, Stderr: stderr,
		TrapCategory: category, TrapLocation: location, TrapControl: string(receipt)}, nil
}
