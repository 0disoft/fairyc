//go:build !linux

package main

import (
	"errors"
	"os/exec"
)

func executeGroup(cmd *exec.Cmd) (int, error) { return 0, errors.New("execution requires Linux amd64") }
