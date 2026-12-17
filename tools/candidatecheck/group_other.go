//go:build !linux

package main

import "os/exec"

func configureGroup(*exec.Cmd) {}
