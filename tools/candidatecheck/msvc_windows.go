package main

import (
	"os/exec"
	"syscall"
)

func init() {
	configure = func(c *exec.Cmd, line string) { c.SysProcAttr = &syscall.SysProcAttr{CmdLine: line} }
}
