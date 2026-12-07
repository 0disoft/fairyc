package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/source"
)

func TestStableFormatCheck(t *testing.T) {
	const canonical = "module nested::engine;\n// keep this comment\nfn i32 main() { return 0; }\n"
	const path = "src/nested/engine.fy"
	for _, test := range []struct {
		name, input, diagnostic string
		code                    int
	}{
		{"canonical", canonical, "", 0},
		{"formatting differs", strings.ReplaceAll(canonical, "\n", "  \r\n"), "fairyc: src/nested/engine.fy: formatting differs\n", 1},
		{"malformed source", "module nested::engine\n", "E0007:", 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeTestSource(t, root, path, test.input)
			code, stdout, stderr := runForTest([]string{"fmt", "--check", path}, root)
			if code != test.code || stdout != "" {
				t.Fatalf("fmt = (%d, %q, %q), want status %d and empty stdout", code, stdout, stderr, test.code)
			}
			if test.code == 3 {
				if !strings.HasPrefix(stderr, path+":") || !strings.Contains(stderr, test.diagnostic) || strings.Contains(stderr, "E0002:") {
					t.Fatalf("unexpected syntax diagnostic: %q", stderr)
				}
			} else if stderr != test.diagnostic {
				t.Fatalf("stderr = %q, want %q", stderr, test.diagnostic)
			}
			if test.code == ExitSuccess {
				code, _, stderr := runForTest([]string{"experimental", "check-syntax", path}, root)
				if code != ExitSourceDiagnostics || !strings.Contains(stderr, "E0002:") {
					t.Fatalf("regular syntax check lost module path validation: (%d, %q)", code, stderr)
				}
			}
			got, err := os.ReadFile(filepath.Join(root, path))
			if err != nil || string(got) != test.input {
				t.Fatalf("input changed: %q, %v", got, err)
			}
			entries, err := os.ReadDir(root)
			if err != nil || len(entries) != 1 || entries[0].Name() != "src" {
				t.Fatalf("unexpected workspace contents: %v, %v", entries, err)
			}
		})
	}

	t.Run("input errors and help", func(t *testing.T) {
		root := t.TempDir()
		for _, args := range [][]string{
			{"fmt"}, {"fmt", "--check"}, {"fmt", "--write", path},
			{"fmt", "--check", "main.txt"}, {"fmt", "--check", "../outside.fy"},
			{"fmt", "--check", filepath.Join(root, path)}, {"fmt", "--check", path, "extra.fy"},
			{"fmt", "--check", "missing.fy"},
		} {
			code, stdout, stderr := runForTest(args, root)
			if code != ExitInvalidInvocation || stdout != "" || stderr == "" {
				t.Fatalf("fmt %q = (%d, %q, %q)", args, code, stdout, stderr)
			}
		}
		if code, stdout, stderr := runForTest([]string{"fmt", "--help"}, root); code != 0 || stdout != usage || stderr != "" {
			t.Fatalf("fmt help = (%d, %q, %q)", code, stdout, stderr)
		}
		writeTestSource(t, root, "large.fy", strings.Repeat(" ", source.DefaultLimits().MaxBytes+1))
		if code, stdout, stderr := runForTest([]string{"fmt", "--check", "large.fy"}, root); code != 2 || stdout != "" || !strings.Contains(stderr, "formatting limit") {
			t.Fatalf("oversized input = (%d, %q, %q)", code, stdout, stderr)
		}
	})

	t.Run("diagnostic write error", func(t *testing.T) {
		root := t.TempDir()
		writeTestSource(t, root, path, canonical+"  ")
		var stdout bytes.Buffer
		code := Run([]string{"fmt", "--check", path}, root, &stdout, failingWriter{})
		if code != ExitInternalFailure || stdout.Len() != 0 {
			t.Fatalf("failed diagnostic = (%d, %q)", code, stdout.String())
		}
	})
}
