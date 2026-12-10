package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCandidateCheckJSONParity(t *testing.T) {
	executable := os.Getenv("FAIRYC_CHECK_JSON_CANDIDATE")
	if executable == "" {
		t.Skip("set FAIRYC_CHECK_JSON_CANDIDATE to the absolute path of an authored candidate CLI")
	}
	if !filepath.IsAbs(executable) {
		t.Fatal("FAIRYC_CHECK_JSON_CANDIDATE must be an absolute path")
	}
	proveCandidateCheckJSONParity(t, executable)
}

func proveCandidateCheckJSONParity(t *testing.T, executable string) {
	compare := func(t *testing.T, candidate, reference string, exit int, args ...string) {
		t.Helper()
		status, stdout, stderr := runForTest(append([]string{"check"}, args...), reference)
		want := publicCLIObservation{status: status, stdout: stdout, stderr: stderr}
		if want.status != exit || want.stdout == "" || want.stderr != "" {
			t.Fatalf("unexpected Go reference: %+v", want)
		}
		requirePublicCLIObservation(t, observePublicCLI(t, candidate, executable, append([]string{"check"}, args...)...), want)
	}
	compareLocks := func(t *testing.T, candidate, reference string) {
		t.Helper()
		want, err := os.ReadFile(filepath.Join(reference, "fairy.lock"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(candidate, "fairy.lock"))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("candidate lock differs from Go lock: %v", err)
		}
	}
	pair := func(t *testing.T, source string) (candidate, reference string) {
		t.Helper()
		return writeWorkspaceSessionFixture(t, source), writeWorkspaceSessionFixture(t, source)
	}

	t.Run("success and lock failures", func(t *testing.T) {
		candidate, reference := pair(t, workspaceSessionRootSource)
		compare(t, candidate, reference, ExitPackageFailure, "--locked", "--json")
		if _, err := os.Stat(filepath.Join(candidate, "fairy.lock")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("locked check created a lock: %v", err)
		}
		compare(t, candidate, reference, ExitSuccess, "--json")
		compareLocks(t, candidate, reference)
		compare(t, candidate, reference, ExitSuccess, "--json")
		lock := filepath.Join(candidate, "fairy.lock")
		stamp := time.Unix(1_700_000_000, 0)
		if err := os.Chtimes(lock, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		compare(t, candidate, reference, ExitSuccess, "--json", "--locked")
		compareLocks(t, candidate, reference)
		if info, err := os.Stat(lock); err != nil || !info.ModTime().Equal(stamp) {
			t.Fatalf("locked check rewrote the lock: %v", err)
		}
		text := observePublicCLI(t, candidate, executable, "check", "--locked")
		requirePublicCLIObservation(t, text, publicCLIObservation{stdout: "check ok: 2 instance(s), 2 source file(s), 2 MIR function(s), lock verified\n"})
		for _, root := range []string{candidate, reference} {
			writeWorkspaceFile(t, root, "src/main.fy", workspaceSessionRootSource+"// stale lock\n")
		}
		compare(t, candidate, reference, ExitPackageFailure, "--locked", "--json")
		compareLocks(t, candidate, reference)
		for _, root := range []string{candidate, reference} {
			writeWorkspaceFile(t, root, "fairy.lock", "{invalid")
		}
		compare(t, candidate, reference, ExitPackageFailure, "--locked", "--json")
		for _, root := range []string{candidate, reference} {
			writeWorkspaceFile(t, root, "fairy.toml", "{invalid")
		}
		compare(t, candidate, reference, ExitPackageFailure, "--locked", "--json")
	})

	t.Run("syntax before lock", func(t *testing.T) {
		candidate, reference := pair(t, "module main;\r\nfn i32 main() { /* 😀 */ return 42 }\r\n")
		compare(t, candidate, reference, ExitSourceDiagnostics, "--json", "--locked")
	})

	t.Run("return type in member source", func(t *testing.T) {
		candidate, reference := pair(t, workspaceSessionRootSource)
		for _, root := range []string{candidate, reference} {
			manifest := strings.Replace(workspaceSessionMemberManifest, `source = "src"`, `source = "nested/src"`, 1)
			writeWorkspaceFile(t, root, "libs/answer/fairy.toml", manifest)
			writeWorkspaceFile(t, root, "libs/answer/nested/src/answer.fy", "module answer;\r\npub fn i32 value() { /* 😀 */ return false; }\r\n")
		}
		compare(t, candidate, reference, ExitSourceDiagnostics, "--json")
		compareLocks(t, candidate, reference)
		compare(t, candidate, reference, ExitSourceDiagnostics, "--locked", "--json")
	})

	t.Run("bare return in non-void function", func(t *testing.T) {
		candidate, reference := pair(t, "module main;\r\nfn i32 main() { /* 😀 */ return; }\r\n")
		compare(t, candidate, reference, ExitSourceDiagnostics, "--json")
		compareLocks(t, candidate, reference)
		compare(t, candidate, reference, ExitSourceDiagnostics, "--locked", "--json")
	})

	t.Run("invocation and uncovered diagnostics", func(t *testing.T) {
		root := writeWorkspaceSessionFixture(t, "module main;\nfn i32 main() { return missing; }\n")
		for _, options := range [][]string{{"--json", "--json"}, {"--json", "--locked", "--locked"}, {"--json", "src/main.fy"}, {"--json", "--cache"}} {
			got := observePublicCLI(t, root, executable, append([]string{"check"}, options...)...)
			if got.status != ExitInvalidInvocation || got.stdout != "" || got.stderr == "" {
				t.Fatalf("invalid JSON check %v: %+v", options, got)
			}
		}
		if _, err := os.Stat(filepath.Join(root, "fairy.lock")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("invalid invocation touched the workspace: %v", err)
		}
		got := observePublicCLI(t, root, executable, "check", "--json")
		requirePublicCLIObservation(t, got, publicCLIObservation{
			status: ExitInternalFailure, stderr: "fairyc: candidate check --json cannot report this diagnostic; use the Go CLI\n",
		})
	})
}
