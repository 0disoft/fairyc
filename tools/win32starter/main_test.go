package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStandalone(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "make.exe")
	if out, e := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, out)
	}
	run := func(dest string, success bool, opts ...string) {
		t.Helper()
		cmd := exec.Command(exe, append([]string{dest}, opts...)...)
		cmd.Dir = "../.."
		out, e := cmd.CombinedOutput()
		if (e == nil) != success {
			t.Fatalf("%v %s", e, out)
		}
	}
	dir := filepath.Join(root, "독립 도구")
	args := []string{"--name", "small-tool", "--uid", "example.small-tool", "--title", `검증 "도구" Ω`}
	run(dir, true, args...)
	path := filepath.Join(dir, "native", "app.rc")
	before, e := os.ReadFile(path)
	if e != nil || !strings.Contains(string(before), `검증 ""도구"" Ω`) {
		t.Fatalf("%v %s", e, before)
	}
	run(dir, false, args...)
	args[5] = "overwrite"
	run(dir, false, args...)
	after, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("overwritten")
	}
	invalid := filepath.Join(root, "invalid")
	for _, opts := range [][]string{{"--name", "CON", "--uid", "example.tool"}, {"--name", "tool", "--uid", "example.bad-"}, {"--name", "tool", "--uid", "example.tool", "--title", "bad\nvalue"}, {"--name", "tool", "--uid", "example.tool", "--icon", filepath.Join(root, "missing.ico")}} {
		run(invalid, false, opts...)
		if _, e := os.Stat(invalid); !os.IsNotExist(e) {
			t.Fatal("published invalid project")
		}
	}
}
