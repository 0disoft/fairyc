package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestReceiptWriteFailurePreservesCheckpoint(t *testing.T) {
	if path := os.Getenv("FAIRYC_TEST_LIMITED_RECEIPT"); path != "" {
		// Restrict only this child so the write stops after the first 128 bytes.
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 128, Max: 128}); err != nil {
			t.Fatal(err)
		}
		if err := writeJSON(path, strings.Repeat("x", 512)); err == nil {
			t.Fatal("expected write failure")
		}
		return
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "receipt.json")
	if err := writeJSON(path, "previous"); err != nil {
		t.Fatal(err)
	}
	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestReceiptWriteFailurePreservesCheckpoint$")
	child.Env = append(os.Environ(), "FAIRYC_TEST_LIMITED_RECEIPT="+path)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "\"previous\"\n" {
		t.Fatalf("lost previous receipt: %d bytes, %v", len(data), err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	if err := writeJSON(path, "next"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "\"next\"\n" {
		t.Fatal(string(data), err)
	}
}
