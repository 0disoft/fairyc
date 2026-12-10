//go:build !windows && !linux && !darwin

package cdriver

import "os/exec"

func configureToolCancellation(command *exec.Cmd) {}
