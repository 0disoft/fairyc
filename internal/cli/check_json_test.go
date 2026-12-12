package cli

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestStableCheckJSON(t *testing.T) {
	proveStableCheckJSON(t, func(_ *testing.T, root string, args ...string) publicCLIObservation {
		code, stdout, stderr := runForTest(args, root)
		return publicCLIObservation{status: code, stdout: stdout, stderr: stderr}
	})
}

func TestReleaseInstalledCheckJSON(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to test an extracted release compiler")
	}
	if !filepath.IsAbs(compiler) {
		t.Fatal("FAIRYC_RELEASE_COMPILER must be an absolute executable path")
	}
	proveStableCheckJSON(t, func(t *testing.T, root string, args ...string) publicCLIObservation {
		return observePublicCLI(t, root, compiler, args...)
	})
}

func proveStableCheckJSON(t *testing.T, observe func(*testing.T, string, ...string) publicCLIObservation) {
	requireJSON := func(t *testing.T, root string, status int, json string, args ...string) {
		t.Helper()
		requirePublicCLIObservation(t, observe(t, root, append([]string{"check"}, args...)...), publicCLIObservation{
			status: status, stdout: json + "\n",
		})
	}
	okReport := func(lock string) string {
		return `{"schemaVersion":"fairyc.check-report/v1","status":"ok","lock":"` + lock +
			`","summary":{"instances":2,"sourceFiles":2,"mirFunctions":2},"diagnostics":[]}`
	}
	t.Run("lock and cache", func(t *testing.T) {
		root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
		requireJSON(t, root, ExitSuccess, okReport("unlocked"), "--json")
		requireJSON(t, root, ExitSuccess, okReport("unlocked"), "--json")
		if got := observe(t, root, "lock"); got.status != 0 {
			t.Fatal(got)
		}
		lockPath := filepath.Join(root, "fairy.lock")
		original, err := os.ReadFile(lockPath)
		if err != nil {
			t.Fatal(err)
		}
		requireJSON(t, root, ExitSuccess, okReport("verified"), "--json", "--locked")
		requireJSON(t, root, ExitSuccess, okReport("verified"), "--json", "--locked", "--cache")
		requireJSON(t, root, ExitSuccess, okReport("verified"), "--cache", "--locked", "--json")
		if _, err := cdriver.HostNativeTarget(); err == nil {
			var record string
			cache := filepath.Join(root, filepath.FromSlash(checkCachePath))
			if err := filepath.WalkDir(cache, func(path string, entry fs.DirEntry, err error) error {
				if err == nil && !entry.IsDir() && filepath.Ext(path) == ".json" {
					record = path
				}
				return err
			}); err != nil || record == "" {
				t.Fatalf("missing check cache record: %v", err)
			}
			if err := os.WriteFile(record, []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
			requireJSON(t, root, ExitSuccess, okReport("verified"), "--locked", "--cache", "--json")
		}
		if after, err := os.ReadFile(lockPath); err != nil || !bytes.Equal(after, original) {
			t.Fatalf("locked JSON checks changed fairy.lock: %v", err)
		}
	})

	t.Run("syntax byte position", func(t *testing.T) {
		const source = "module main;\r\nfn i32 main() { /* 😀 private_source_marker */ return 42 }\r\n"
		root := writeWorkspaceSessionFixture(t, source)
		got := observe(t, root, "check", "--json")
		offset := strings.Index(source, "42") + len("42")
		report := parseCheckJSONFixture(t, got, root, ExitSourceDiagnostics)
		if report.Lock != nil || len(report.Diagnostics) != 1 {
			t.Fatalf("expected one unlocked parser diagnostic: %s", got.stdout)
		}
		item := report.Diagnostics[0]
		if item.Code != "E0007" || item.Location == nil || *item.Location != (checkJSONLocation{"src/main.fy", offset, offset}) {
			t.Fatalf("expected E0007 at UTF-8 byte %d: %s", offset, got.stdout)
		}
		requirePublicCLIObservation(t, observe(t, root, "check", "--locked", "--cache", "--json"), got)
	})

	t.Run("semantic related path", func(t *testing.T) {
		const source = "module main;\nimport answer as answer;\nfn i32 main() { /* 😀 private_source_marker */ return answer::value(42); }\n"
		const member = "module answer;\npub fn i32 value(bool arg) { return 0; }\n"
		const memberPath = "libs/answer/nested/src/answer.fy"
		root := writeWorkspaceSessionFixture(t, source)
		manifest := strings.Replace(workspaceSessionMemberManifest, `source = "src"`, `source = "nested/src"`, 1)
		writeWorkspaceFile(t, root, "libs/answer/fairy.toml", manifest)
		writeWorkspaceFile(t, root, memberPath, member)
		got := observe(t, root, "check", "--json")
		report := parseCheckJSONFixture(t, got, root, ExitSourceDiagnostics)
		if report.Lock == nil || *report.Lock != "unlocked" || len(report.Diagnostics) != 1 {
			t.Fatalf("expected one semantic diagnostic without a lock update: %s", got.stdout)
		}
		item := report.Diagnostics[0]
		offset := strings.Index(source, "42")
		if item.Code != "E1006" || item.Location == nil || *item.Location != (checkJSONLocation{"src/main.fy", offset, offset + len("42")}) ||
			len(item.Related) != 1 || item.Related[0].Role != "expected-type" || item.Related[0].Location == nil ||
			item.Related[0].Location.Path != memberPath {
			t.Fatalf("expected E1006 and a workspace-relative related span: %s", got.stdout)
		}
		related := item.Related[0].Location
		if related.StartByte < 0 || related.EndByte > len(member) || related.StartByte >= related.EndByte ||
			!strings.Contains(member[related.StartByte:related.EndByte], "bool") {
			t.Fatalf("related span did not identify the parameter type: %s", got.stdout)
		}
		if got := observe(t, root, "lock"); got.status != 0 {
			t.Fatal(got)
		}
		locked := observe(t, root, "check", "--locked", "--cache", "--json")
		requirePublicCLIObservation(t, locked, publicCLIObservation{
			status: ExitSourceDiagnostics, stdout: strings.Replace(got.stdout, `"lock":"unlocked"`, `"lock":"verified"`, 1),
		})
	})

	t.Run("failure routing", func(t *testing.T) {
		root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
		failure := func(code string) string {
			return `{"schemaVersion":"fairyc.check-report/v1","status":"failed","lock":null,"summary":null,"diagnostics":[{"code":"` +
				code + `","location":null}]}`
		}
		requireJSON(t, root, ExitPackageFailure, failure("lock-failure"), "--json", "--locked")
		requireJSON(t, root, ExitSuccess, okReport("unlocked"), "--json")
		if got := observe(t, root, "lock"); got.status != 0 {
			t.Fatal(got)
		}
		writeWorkspaceFile(t, root, "src/main.fy", workspaceSessionRootSource+"// changed\n")
		requireJSON(t, root, ExitPackageFailure, failure("lock-failure"), "--json", "--locked", "--cache")
		writeWorkspaceFile(t, root, "fairy.lock", "private_source_marker")
		requireJSON(t, root, ExitPackageFailure, failure("lock-failure"), "--json", "--locked")
		writeWorkspaceFile(t, root, "fairy.toml", "private_source_marker")
		requireJSON(t, root, ExitPackageFailure, failure("workspace-failure"), "--json", "--locked")
		for _, args := range [][]string{{"--json", "--json"}, {"--json", "--cache"}, {"--json", "src/main.fy"}} {
			got := observe(t, root, "check", args[0], args[1])
			if got.status != ExitInvalidInvocation || got.stdout != "" || got.stderr == "" {
				t.Fatalf("invalid JSON check %v: %+v", args, got)
			}
		}
	})

	t.Run("unsupported source", func(t *testing.T) {
		const source = "module main;\n@private_source_marker\nfn i32 main() { return 0; }\n"
		root := writeWorkspaceSessionFixture(t, source)
		got := observe(t, root, "check", "--json")
		report := parseCheckJSONFixture(t, got, root, ExitSourceDiagnostics)
		if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != "unsupported-source" ||
			report.Diagnostics[0].Location == nil || report.Diagnostics[0].Location.Path != "src/main.fy" {
			t.Fatalf("expected unsupported-source diagnostic: %s", got.stdout)
		}
	})
}

func parseCheckJSONFixture(t *testing.T, got publicCLIObservation, root string, status int) checkJSONReport {
	t.Helper()
	if got.status != status || got.stderr != "" || !strings.HasSuffix(got.stdout, "\n") ||
		strings.Contains(got.stdout, "private_source_marker") || strings.Contains(got.stdout, filepath.ToSlash(root)) {
		t.Fatalf("unexpected check JSON response: %+v", got)
	}
	var report checkJSONReport
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil ||
		report.SchemaVersion != "fairyc.check-report/v1" || report.Status != "failed" || report.Summary != nil {
		t.Fatalf("invalid failure report: %s (%v)", got.stdout, err)
	}
	return report
}

func TestStableCheckJSONOutputFailure(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	var stderr bytes.Buffer
	code := Run([]string{"check", "--json"}, root, failingWriter{}, &stderr)
	if code != ExitInternalFailure || !strings.Contains(stderr.String(), "write output failed") {
		t.Fatalf("JSON output failure = (%d, %q)", code, stderr.String())
	}
}
