package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/packagesource"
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

func TestStableWorkspaceFormatCheck(t *testing.T) {
	const manifest = "schema = 'fairyc.manifest/v1'\n[package]\nuid = 'example.%s'\nname = '%s'\nversion = '1.0.0'\nlanguage = 'fairyc-language/20'\nsource = '%s'\n"
	const canonical = "module example;\n// 한글 🙂\nfn i32 main() { return 0; }\n"
	const malformed = "module example\n"
	root := t.TempDir()
	inputs := map[string]string{
		"fairy.toml": fmt.Sprintf(manifest, "root", "root", "src") +
			"[workspace]\nmembers = ['member', 'vendor/remote']\n",
		"member/fairy.toml":      fmt.Sprintf(manifest, "member", "member", "code"),
		"fairy.lock":             "intentionally not a valid lock",
		"src/main.fy":            canonical,
		"member/code/main.fy":    canonical,
		"member/tests/member.fy": canonical,
		"tests/root.fy":          canonical,
		"build/ignored.fy":       malformed,
		"scratch/ignored.fy":     malformed,
		"fairy.sources.json": fmt.Sprintf(
			`{"schema":%q,"packages":[{"path":"vendor/remote","packageUid":"example.remote","version":"1.0.0","url":"https://example.invalid/remote.zip","sha256":%q}]}`,
			packagesource.Schema, strings.Repeat("0", 64)),
	}
	for path, contents := range inputs {
		writeTestSource(t, root, path, contents)
	}
	args := []string{"fmt", "--check", "--workspace"}
	check := func() publicCLIObservation {
		code, stdout, stderr := runForTest(args, root)
		return publicCLIObservation{status: code, stdout: stdout, stderr: stderr}
	}
	requirePublicCLIObservation(t, check(), publicCLIObservation{status: ExitSuccess})

	// A materialized remote member has the same exclusion as an absent one.
	inputs["vendor/remote/src/ignored.fy"] = malformed
	inputs["member/code/main.fy"] = canonical + "  "
	inputs["member/tests/member.fy"] = malformed
	inputs["tests/root.fy"] = canonical + "  "
	for _, name := range []string{"vendor/remote/src/ignored.fy", "member/code/main.fy", "member/tests/member.fy", "tests/root.fy"} {
		writeTestSource(t, root, name, inputs[name])
	}
	got := check()
	lines := strings.Split(strings.TrimSuffix(got.stderr, "\n"), "\n")
	if got.status != ExitSourceDiagnostics || got.stdout != "" || len(lines) != 3 ||
		lines[0] != "fairyc: member/code/main.fy: formatting differs" ||
		!strings.HasPrefix(lines[1], "member/tests/member.fy:") || !strings.Contains(lines[1], "E0007:") ||
		lines[2] != "fairyc: tests/root.fy: formatting differs" {
		t.Fatalf("workspace fmt = %+v", got)
	}
	for path, want := range inputs {
		if contents := readSourceFixture(t, root, path); string(contents) != want {
			t.Fatalf("workspace format changed %s: %q", path, contents)
		}
	}
	writeTestSource(t, root, "member/tests/member.fy", canonical)
	requirePublicCLIObservation(t, check(), publicCLIObservation{
		status: ExitFormattingDifference,
		stderr: "fairyc: member/code/main.fy: formatting differs\nfairyc: tests/root.fy: formatting differs\n",
	})
	var stdout bytes.Buffer
	if code := Run(args, root, &stdout, failingWriter{}); code != ExitInternalFailure || stdout.Len() != 0 {
		t.Fatalf("workspace format with failed output = (%d, %q)", code, stdout.String())
	}

	writeTestSource(t, root, "src/oversized.fy", strings.Repeat(" ", source.DefaultLimits().MaxBytes+1))
	got = check()
	if got.status != ExitInvalidInvocation || got.stdout != "" || !strings.Contains(got.stderr, "src/oversized.fy:") {
		t.Fatalf("oversized workspace input = %+v", got)
	}
}
