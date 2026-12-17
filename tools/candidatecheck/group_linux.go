package main

import (
	"os/exec"
	"syscall"
)

// A timed-out compiler can still have a native linker or test process attached.
func configureGroup(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
}
