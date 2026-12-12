package cli

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
)

func TestStableLockedCheckCache(t *testing.T) {
	if _, err := cdriver.HostNativeTarget(); err != nil {
		t.Skip("persistent check cache requires a supported host target")
	}
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	if code, _, stderr := runForTest([]string{"lock"}, root); code != ExitSuccess {
		t.Fatal(stderr)
	}
	lockPath := filepath.Join(root, "fairy.lock")
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	baselineLock := read(lockPath)
	sameCheck := func(expected int) {
		t.Helper()
		code, stdout, stderr := runForTest([]string{"check", "--locked"}, root)
		gotCode, gotOut, gotErr := runForTest([]string{"check", "--cache", "--locked"}, root)
		if code != expected || gotCode != code || gotOut != stdout || gotErr != stderr {
			t.Fatalf("cache check differs: (%d, %q, %q), want (%d, %q, %q), expected status %d",
				gotCode, gotOut, gotErr, code, stdout, stderr, expected)
		}
	}
	cacheReport := func() workspacecompiler.Report {
		t.Helper()
		workspace, _, err := loadWorkspaceWithLock(root, true)
		if err != nil {
			t.Fatal(err)
		}
		prepared, err := workspacecompiler.Prepare(workspace)
		if err != nil {
			t.Fatal(err)
		}
		result, ok := checkWorkspaceFromCache(prepared)
		if !ok || !result.Compiler.Verified {
			t.Fatal("cannot verify workspace with its cache")
		}
		return result.Cache
	}
	for _, args := range [][]string{{"check", "--cache"}, {"check", "--cache", "--locked", "--cache"}, {"check", "--cache", "--locked", "--locked"}} {
		if code, out, err := runForTest(args, root); code != ExitInvalidInvocation || out != "" || err == "" {
			t.Fatalf("invalid cache invocation %v: %d %q %q", args, code, out, err)
		}
	}
	cache := filepath.Join(root, filepath.FromSlash(checkCachePath))
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatalf("ordinary or invalid invocation wrote a cache: %v", err)
	}
	sameCheck(ExitSuccess)
	if report := cacheReport(); report.Outcome != workspacecompiler.OutcomeAllHit || report.Hits != 2 || report.Lowered {
		t.Fatalf("second session did not reuse verified MIR: %+v", report)
	}
	var record string
	if err := filepath.WalkDir(cache, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			record = path
			return fs.SkipAll
		}
		return err
	}); err != nil || record == "" {
		t.Fatalf("find cache record: %v", err)
	}
	if err := os.WriteFile(record, []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	sameCheck(ExitSuccess)
	if report := cacheReport(); report.Outcome != workspacecompiler.OutcomeAllHit || report.Hits != 2 {
		t.Fatalf("corrupt record did not recover: %+v", report)
	}
	if !bytes.Equal(read(lockPath), baselineLock) {
		t.Fatal("cached checks modified the lock")
	}

	for _, step := range []struct {
		source string
		hits   int
	}{
		{"module answer; pub fn i32 value() { return 43; }", 1},
		{"module answer; pub fn i32 value() { return 43; } pub fn i32 extra() { return 1; }", 0},
	} {
		writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", step.source)
		sameCheck(ExitPackageFailure)
		if code, _, stderr := runForTest([]string{"lock"}, root); code != ExitSuccess {
			t.Fatal(stderr)
		}
		report := cacheReport()
		if report.Hits != step.hits || report.Uninspected != 0 || (step.hits > 0 && report.Outcome != workspacecompiler.OutcomePartialHit) || report.Misses != 2-step.hits || !report.Lowered {
			t.Fatalf("dependency edit invalidated the wrong set: %+v", report)
		}
		sameCheck(ExitSuccess)
	}

	writeWorkspaceFile(t, root, "src/main.fy", "module main; fn i32 main() { return missing; }")
	if code, _, _ := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics {
		t.Fatalf("semantic diagnostic fixture: %d", code)
	}
	if code, _, err := runForTest([]string{"lock"}, root); code != 0 {
		t.Fatal(err)
	}
	sameCheck(ExitSourceDiagnostics)
	writeWorkspaceFile(t, root, "src/main.fy", "module main; fn i32 main() { return 1 }")
	sameCheck(ExitSourceDiagnostics)
}

func TestStableLockedCheckCacheFallsBackForBlockedBuild(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	if code, _, stderr := runForTest([]string{"lock"}, root); code != ExitSuccess {
		t.Fatal(stderr)
	}
	writeWorkspaceFile(t, root, "build", "unrelated")
	expected := "check ok: 2 instance(s), 2 source file(s), 2 MIR function(s), lock verified\n"
	if code, out, err := runForTest([]string{"check", "--locked", "--cache"}, root); code != ExitSuccess || out != expected || err != "" {
		t.Fatalf("blocked cache changed CLI result: %d %q %q", code, out, err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "build")); err != nil || string(data) != "unrelated" {
		t.Fatalf("blocked path modified: %q %v", data, err)
	}
}

func TestReleaseInstalledCheckCache(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to test an extracted release compiler")
	}
	if !filepath.IsAbs(compiler) {
		t.Fatal("FAIRYC_RELEASE_COMPILER must be an absolute executable path")
	}
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, "lock"), publicCLIObservation{stdout: "lock updated\n"})
	if got := observePublicCLI(t, root, compiler, "check"); got.status != ExitSuccess || got.stderr != "" {
		t.Fatalf("prepare lock: %+v", got)
	}
	lockPath := filepath.Join(root, "fairy.lock")
	lock, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	want := publicCLIObservation{
		stdout: "check ok: 2 instance(s), 2 source file(s), 2 MIR function(s), lock verified\n",
	}
	requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, "check", "--locked"), want)
	for range 2 {
		requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, "check", "--locked", "--cache"), want)
	}
	var record string
	cache := filepath.Join(root, filepath.FromSlash(checkCachePath))
	if err := filepath.WalkDir(cache, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && filepath.Ext(path) == ".json" {
			record = path
		}
		return err
	}); err != nil || record == "" {
		t.Fatalf("missing persistent cache record: %v", err)
	}
	if err := os.WriteFile(record, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, "check", "--locked", "--cache"), want)
	after, err := os.ReadFile(lockPath)
	if err != nil || !bytes.Equal(lock, after) {
		t.Fatalf("locked cache checks changed fairy.lock: %v", err)
	}
}
