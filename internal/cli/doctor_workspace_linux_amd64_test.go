package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/lockfile"
)

func workspaceDoctorReport(t *testing.T, root string, want int) workspaceHealth {
	t.Helper()
	code, out, diag := runForTest([]string{"doctor", "--workspace", "--json"}, root)
	var got workspaceHealth
	if code != want || diag != "" || json.Unmarshal([]byte(out), &got) != nil || got.Schema != "fairyc.doctor-workspace/v1" {
		t.Fatalf("workspace doctor: %d %s %s", code, out, diag)
	}
	return got
}

func TestWorkspaceDoctorSourceAndNative(t *testing.T) {
	root := t.TempDir()
	writeVecI64ViewWorkspace(t, root, "module main; fn i32 main(){return 0;}")
	for _, args := range [][]string{{"--workspace", "--workspace"}, {"--workspace", "--json", "--json"}, {"--workspace", "--target", "x86_64-linux-gnu"}} {
		if code, out, _ := runForTest(append([]string{"doctor"}, args...), root); code != ExitInvalidInvocation || out != "" {
			t.Fatal(args, code, out)
		}
	}
	first := workspaceDoctorReport(t, root, 0)
	if first.Lock != "missing" || first.Source != "loaded" || first.Packages != 1 || !reviewHandoffDigest(first.SourceSHA256) || first.Compiler != "gcc" || first.CheckCache != "absent" {
		t.Fatalf("%+v", first)
	}
	for _, file := range []string{"build", "fairy.lock"} {
		if _, err := os.Stat(filepath.Join(root, file)); !os.IsNotExist(err) {
			t.Fatal(file, err)
		}
	}
	prepareNativeProfile(t, root)
	stored := readSourceFixture(t, root, lockfile.FileName)
	next := workspaceDoctorReport(t, root, 0)
	if next.SourceSHA256 != first.SourceSHA256 || next.Lock != "matched" || len(next.NativeKeys) != 2 {
		t.Fatalf("%+v", next)
	}
	if code, out, diag := runForTest([]string{"doctor", "--workspace"}, root); code != 0 || diag != "" || !strings.Contains(out, "lock: matched") {
		t.Fatal(code, out, diag)
	}
	writeWorkspaceFile(t, root, "src/main.fy", "module main; fn i32 main(){return 1;}")
	stale := workspaceDoctorReport(t, root, ExitPackageFailure)
	if stale.Lock != "stale" || stale.SourceSHA256 == first.SourceSHA256 || !bytes.Equal(stored, readSourceFixture(t, root, lockfile.FileName)) {
		t.Fatal(stale)
	}
	writeWorkspaceFile(t, root, "fairy.lock", "{}")
	invalid := workspaceDoctorReport(t, root, ExitPackageFailure)
	if invalid.Lock != "invalid" || len(invalid.Diagnostics) == 0 {
		t.Fatal(invalid)
	}
}

func TestWorkspaceDoctorOffline(t *testing.T) {
	root := remoteCLIWorkspace(t)
	for _, args := range [][]string{{"experimental", "fetch-packages", "--offline"}, {"lock"}} {
		if code, _, diag := runForTest(args, root); code != 0 {
			t.Fatal(diag)
		}
	}
	if r := workspaceDoctorReport(t, root, 0); r.Offline != "ready" {
		t.Fatal(r)
	}
	vendor := filepath.Join(root, "vendor")
	if err := os.Rename(vendor, filepath.Join(root, "original")); err != nil {
		t.Fatal(err)
	}
	if r := workspaceDoctorReport(t, root, ExitPackageFailure); r.Offline != "restore_needed" {
		t.Fatal(r)
	}
	if _, err := os.Stat(vendor); !os.IsNotExist(err) {
		t.Fatal("doctor installed packages", err)
	}
}
