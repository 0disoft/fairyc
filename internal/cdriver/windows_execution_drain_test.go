//go:build windows

package cdriver

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestWindowsExecutionDrainHelper(t *testing.T) {
	mode := os.Getenv("FAIRYC_EXECUTION_DRAIN_MODE")
	if mode == "" {
		return
	}
	if mode == "descendant" {
		if err := os.WriteFile(os.Getenv("FAIRYC_EXECUTION_DRAIN_PID"), []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
			os.Exit(2)
		}
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	_, _ = os.Stdout.Write([]byte("out\x00\xff"))
	_, _ = os.Stderr.Write([]byte("err\x00\xff"))
	if mode == "success" {
		os.Exit(0)
	}
	if mode == "failure" {
		os.Exit(23)
	}
	// Use the original test image so the descendant cannot hold the owned
	// temporary program.exe open after its parent has exited.
	child := exec.Command(os.Getenv("FAIRYC_EXECUTION_DRAIN_IMAGE"), "-test.run=^TestWindowsExecutionDrainHelper$")
	child.Env = replaceWindowsEnvironment(os.Environ(), "FAIRYC_EXECUTION_DRAIN_MODE", "descendant")
	child.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	if err := child.Start(); err != nil {
		os.Exit(2)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if data, err := os.ReadFile(os.Getenv("FAIRYC_EXECUTION_DRAIN_PID")); err == nil && string(data) == strconv.Itoa(child.Process.Pid) {
			break
		}
		if time.Now().After(deadline) {
			os.Exit(2)
		}
		time.Sleep(time.Millisecond)
	}
	if mode == "timeout" {
		time.Sleep(30 * time.Second)
	}
	os.Exit(0)
}

func TestWindowsExecutionBoundsInheritedOutput(t *testing.T) {
	image, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, trap := range []bool{false, true} {
		for _, mode := range []string{"exited", "timeout"} {
			t.Run(fmt.Sprintf("trap=%t/%s", trap, mode), func(t *testing.T) {
				pidFile := filepath.Join(t.TempDir(), "descendant.pid")
				t.Setenv("FAIRYC_EXECUTION_DRAIN_MODE", mode)
				t.Setenv("FAIRYC_EXECUTION_DRAIN_PID", pidFile)
				t.Setenv("FAIRYC_EXECUTION_DRAIN_IMAGE", os.Args[0])
				timeout := 10 * time.Second
				if mode == "timeout" {
					// The execution budget includes Windows loading two test images.
					// Bound pipe draining independently after the deadline.
					timeout = 6 * time.Second
				}
				type execution struct {
					outcome WindowsHostOutcome
					err     error
				}
				done := make(chan execution, 1)
				started := time.Now()
				go func() {
					outcome, err := executeWindowsMSVCArtifactWithInputArgsAndTimeout(WindowsHostArtifact{Bytes: image, TrapControl: trap},
						"drain helper", nil, []string{"-test.run=^TestWindowsExecutionDrainHelper$"}, timeout)
					done <- execution{outcome: outcome, err: err}
				}()
				// Always kill the exact descendant and join the execution, even if
				// the old unbounded implementation fails this regression.
				var process *os.Process
				joined := false
				defer func() {
					if process != nil {
						_ = process.Kill()
						defer process.Release()
					}
					if !joined {
						select {
						case <-done:
						case <-time.After(12 * time.Second):
							t.Error("execution did not finish after descendant cleanup")
						}
					}
				}()
				startup := time.NewTimer(timeout + 2*time.Second)
				defer startup.Stop()
				poll := time.NewTicker(10 * time.Millisecond)
				defer poll.Stop()
				for process == nil {
					data, _ := os.ReadFile(pidFile)
					if pid, parseErr := strconv.Atoi(string(data)); parseErr == nil && pid > 0 {
						var findErr error
						process, findErr = os.FindProcess(pid)
						if findErr != nil {
							t.Fatal(findErr)
						}
						break
					}
					select {
					case result := <-done:
						joined = true
						t.Fatalf("execution finished before descendant readiness: %+v, %v", result.outcome, result.err)
					case <-startup.C:
						t.Fatal("descendant did not report readiness")
					case <-poll.C:
					}
				}
				completion := 4 * time.Second
				if mode == "timeout" {
					completion += max(0, time.Until(started.Add(timeout)))
				}
				select {
				case result := <-done:
					joined = true
					if mode == "timeout" {
						if !errors.Is(result.err, context.DeadlineExceeded) || !strings.Contains(result.err.Error(), "executable exceeded "+timeout.String()) {
							t.Fatalf("lost timeout diagnostic: %v", result.err)
						}
					} else if !errors.Is(result.err, exec.ErrWaitDelay) {
						t.Fatalf("incomplete output must fail with ErrWaitDelay: %+v, %v", result.outcome, result.err)
					}
				case <-time.After(completion):
					t.Fatal("execution remained blocked by descendant output handles")
				}
			})
		}
	}
}

func TestWindowsExecutionDrainPreservesCompletedOutput(t *testing.T) {
	image, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, trap := range []bool{false, true} {
		for _, code := range []int32{0, 23} {
			t.Run(fmt.Sprintf("trap=%t/exit=%d", trap, code), func(t *testing.T) {
				mode := "success"
				if code != 0 {
					mode = "failure"
				}
				t.Setenv("FAIRYC_EXECUTION_DRAIN_MODE", mode)
				out, err := executeWindowsMSVCArtifactWithInputArgsAndTimeout(WindowsHostArtifact{Bytes: image, TrapControl: trap},
					"drain helper", nil, []string{"-test.run=^TestWindowsExecutionDrainHelper$"}, 5*time.Second)
				if err != nil || out.ExitCode != code || out.Stdout != "out\x00\xff" || out.Stderr != "err\x00\xff" || out.TrapControl != "" {
					t.Fatalf("completed output changed: %+v, %v", out, err)
				}
			})
		}
	}
}
