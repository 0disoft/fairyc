package cli

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
)

func TestStableLockedBuildCache(t *testing.T) {
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Skipf("requires a native host: %v", err)
	}
	if id != target.X8664LinuxGNU {
		t.Skip("native lock requires Linux AMD64 GCC")
	}
	if _, err := cdriver.ResolveNativeToolchain(id, ""); err != nil {
		t.Skipf("requires a native toolchain: %v", err)
	}
	host, _ := cdriver.LookupNativeTarget(id)
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	run := func(args ...string) publicCLIObservation {
		code, stdout, stderr := runForTest(args, root)
		return publicCLIObservation{status: code, stdout: stdout, stderr: stderr}
	}
	refreshLock := func(flags ...string) {
		t.Helper()
		if got := run(append([]string{"lock", "--native"}, flags...)...); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("prepare lock: %+v", got)
		}
	}
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	refreshLock()
	output := "build/app" + host.ExecutableSuffix
	wantBuild := func(profile string) publicCLIObservation {
		return publicCLIObservation{stdout: fmt.Sprintf("built: %s (%s, %s, lock verified)\n", output, id, profile)}
	}
	execute := func(status int) {
		t.Helper()
		exe := filepath.Join(root, filepath.FromSlash(output))
		requirePublicCLIObservation(t, observePublicCLI(t, root, exe), publicCLIObservation{status: status})
	}
	compareLock := func(want []byte) {
		t.Helper()
		if !bytes.Equal(read("fairy.lock"), want) {
			t.Fatal("locked build changed fairy.lock")
		}
	}
	lock := read("fairy.lock")
	requirePublicCLIObservation(t, run("build", "--locked"), wantBuild("development"))
	cache := filepath.Join(root, filepath.FromSlash(checkCachePath))
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatalf("plain build populated the MIR cache: %v", err)
	}
	execute(42)
	requirePublicCLIObservation(t, run("build", "--locked", "--cache"), wantBuild("development"))
	execute(42)
	var record string
	if err := filepath.WalkDir(cache, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && filepath.Ext(path) == ".json" {
			record = path
			return fs.SkipAll
		}
		return err
	}); err != nil || record == "" {
		t.Fatalf("cached build did not publish any cache record: %v", err)
	}
	workspace, _, err := loadWorkspaceWithLock(root, true)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := workspacecompiler.Prepare(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if checked, ok := checkWorkspaceFromCache(prepared); !ok || checked.Cache.Outcome != workspacecompiler.OutcomeAllHit || checked.Cache.Hits != 2 || checked.Cache.Lowered {
		t.Fatalf("build did not populate the shared check cache: %+v", checked.Cache)
	}
	requirePublicCLIObservation(t, run("build", "--locked", "--cache"), wantBuild("development"))
	execute(42)
	if err := os.WriteFile(record, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	requirePublicCLIObservation(t, run("build", "--locked", "--cache"), wantBuild("development"))
	execute(42)
	compareLock(lock)

	for _, edit := range []struct {
		provider string
		exit     int
	}{
		{"module answer; pub fn i32 value() { return 43; }", 43},
		{"module answer; pub fn i32 value() { return 44; } pub fn i32 extra() { return 1; }", 44},
	} {
		oldImage := read(output)
		writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", edit.provider)
		plain := run("build", "--locked", "--release")
		if plain.status != ExitPackageFailure {
			t.Fatalf("stale lock should fail: %+v", plain)
		}
		requirePublicCLIObservation(t, run("build", "--locked", "--release", "--cache"), plain)
		if !bytes.Equal(oldImage, read(output)) {
			t.Fatal("a stale lock replaced the previous executable")
		}
		compareLock(lock)
		refreshLock("--release")
		lock = read("fairy.lock")
		requirePublicCLIObservation(t, run("build", "--locked", "--release", "--cache"), wantBuild("release"))
		execute(edit.exit)
		compareLock(lock)
	}
}
