package cdriver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type posixRunOutcome struct {
	ExitCode                    int32
	Stdout, Stderr, TrapControl string
}

// executePOSIXNative transports a verified native image and the private fd 3
// receipt. The caller owns target, image, and execution-policy validation.
func executePOSIXNative(image []byte, input io.Reader, arguments []string, workingDirectory string, timeout time.Duration, label string, wait func(*exec.Cmd) (error, error)) (posixRunOutcome, error) {
	temporaryRoot, err := os.MkdirTemp("", "fairyc-native-run-")
	if err != nil {
		return posixRunOutcome{}, fmt.Errorf("create %s execution temp root: %w", label, err)
	}
	defer os.RemoveAll(temporaryRoot)
	executablePath := filepath.Join(temporaryRoot, "program")
	if err := os.WriteFile(executablePath, image, 0o700); err != nil {
		return posixRunOutcome{}, fmt.Errorf("materialize %s executable: %w", label, err)
	}
	receiptRead, receiptWrite, err := os.Pipe()
	if err != nil {
		return posixRunOutcome{}, fmt.Errorf("create %s trap channel: %w", label, err)
	}
	defer receiptRead.Close()
	defer receiptWrite.Close()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	command := exec.CommandContext(ctx, executablePath, arguments...)
	configureToolCancellation(command)
	command.Dir = temporaryRoot
	if workingDirectory != "" {
		command.Dir = workingDirectory
	}
	command.Stdin = input
	command.WaitDelay = time.Second
	command.ExtraFiles = []*os.File{receiptWrite}
	output := newBoundedProcessOutput(maxProcessOutput)
	command.Stdout = output.stdoutWriter()
	command.Stderr = output.stderrWriter()
	if err := command.Start(); err != nil {
		return posixRunOutcome{}, fmt.Errorf("start %s executable: %w", label, err)
	}
	if err := receiptWrite.Close(); err != nil {
		cancelErr := command.Cancel()
		waitErr := command.Wait()
		return posixRunOutcome{}, errors.Join(fmt.Errorf("close parent trap channel: %w", err), cancelErr, waitErr)
	}
	runErr, cleanupErr := wait(command)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return posixRunOutcome{}, fmt.Errorf("%s executable exceeded %s: %w", label, timeout, errors.Join(ctx.Err(), cleanupErr))
	}
	if cleanupErr != nil {
		return posixRunOutcome{}, fmt.Errorf("clean up owned %s process group: %w", label, cleanupErr)
	}
	stdout, stderr, truncated := output.values()
	if truncated {
		return posixRunOutcome{}, fmt.Errorf("%s executable exceeded %d output bytes", label, maxProcessOutput)
	}
	exitCode := 0
	if runErr != nil {
		var exitError *exec.ExitError
		if !errors.As(runErr, &exitError) || exitError.ExitCode() < 0 {
			return posixRunOutcome{}, fmt.Errorf("execute %s artifact: %w", label, runErr)
		}
		exitCode = exitError.ExitCode()
	}
	if err := receiptRead.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		return posixRunOutcome{}, fmt.Errorf("bound %s trap channel: %w", label, err)
	}
	receipt, err := io.ReadAll(io.LimitReader(receiptRead, maxTrapControlBytes+1))
	if err != nil {
		return posixRunOutcome{}, fmt.Errorf("read %s trap channel: %w", label, err)
	}
	return posixRunOutcome{ExitCode: int32(exitCode), Stdout: stdout, Stderr: stderr, TrapControl: string(receipt)}, nil
}
