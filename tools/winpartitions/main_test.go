package main

import (
	"os"
	"os/exec"
	"testing"
)

func TestFixture(t *testing.T) {
	dir := t.TempDir()
	value := fixture(dir)
	if value != 25 {
		t.Fatalf("unexpected partition result %d", value)
	}
	if exe := os.Getenv("FAIRYC"); exe != "" {
		cmd := exec.Command(exe, "check")
		cmd.Dir = dir
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%v %s", e, b)
		}
	}
}
