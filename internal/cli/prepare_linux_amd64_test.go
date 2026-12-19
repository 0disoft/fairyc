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

func TestPrepareProfiles(t *testing.T) {
	root := t.TempDir()
	writeVecI64ViewWorkspace(t, root, "module main; fn i32 main(){return 0;}")
	for _, args := range [][]string{{"--all", "--release"}, {"--all", "--all"}, {"--debug"}, {"--json", "--json"}, {"extra"}} {
		if code, out, _ := runForTest(append([]string{"prepare"}, args...), root); code != ExitInvalidInvocation || out != "" {
			t.Fatalf("%v: %d %q", args, code, out)
		}
	}
	prepare := func(status, source, reason string, profiles int, flags ...string) {
		t.Helper()
		code, out, diag := runForTest(append([]string{"prepare", "--json"}, flags...), root)
		var got preparationReport
		if code != 0 || diag != "" || json.Unmarshal([]byte(out), &got) != nil || got.Schema != "fairyc.prepare/v1" || got.Status != status || got.Source != source || len(got.Native) != profiles || got.DryRun != strings.Contains(strings.Join(flags, " "), "--dry-run") {
			t.Fatalf("%v: %d %s %s", flags, code, out, diag)
		}
		if profiles == 4 {
			for i, name := range []string{"development", "development-run", "release", "release-run"} {
				if got.Native[i].Key != "x86_64-linux-gnu/"+name {
					t.Fatalf("profile order: %+v", got.Native)
				}
			}
		}
		for _, n := range got.Native {
			if n.Reason != reason {
				t.Fatal(n)
			}
		}
	}
	prepare("would_update", "missing", "missing", 4, "--all", "--dry-run")
	path := filepath.Join(root, lockfile.FileName)
	for _, name := range []string{path, filepath.Join(root, "build")} {
		if _, e := os.Stat(name); !os.IsNotExist(e) {
			t.Fatalf("unexpected output %s: %v", name, e)
		}
	}
	prepare("updated", "missing", "missing", 2)
	prepare("updated", "matched", "missing", 2, "--release")
	doc, original, err := lockfile.Read(path)
	if err != nil || len(doc.Native) != 4 {
		t.Fatalf("native entries: %v %v", doc.Native, err)
	}
	for _, key := range []string{"development", "development-run", "release", "release-run"} {
		if doc.Native["x86_64-linux-gnu/"+key] == "" {
			t.Fatal(key)
		}
	}
	prepare("unchanged", "matched", "matched", 4, "--all")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	prepare("updated", "missing", "missing", 4, "--all")
	if !bytes.Equal(original, readSourceFixture(t, root, lockfile.FileName)) {
		t.Fatal("combined preparation differs from separate development and release locks")
	}
	for _, cmd := range []string{"build", "run"} {
		for _, release := range []bool{false, true} {
			args := []string{cmd, "--locked"}
			if release {
				args = append(args, "--release")
			}
			if code, _, diag := runForTest(args, root); code != 0 || diag != "" {
				t.Fatalf("%v: %d %s", args, code, diag)
			}
		}
	}
	writeWorkspaceFile(t, root, "src/main.fy", "module main; fn i32 main(){return 1;}")
	prepare("would_update", "stale", "missing", 2, "--dry-run")
	if !bytes.Equal(original, readSourceFixture(t, root, lockfile.FileName)) {
		t.Fatal("preview or locked operations changed lock")
	}
	prepare("updated", "stale", "missing", 2)
	doc, original, err = lockfile.Read(path)
	if err != nil || len(doc.Native) != 2 || doc.Native["x86_64-linux-gnu/release"] != "" {
		t.Fatal("stale profiles retained")
	}
	writeWorkspaceFile(t, root, "src/main.fy", "module main;fn i32 main(){return missing;}")
	if code, out, _ := runForTest([]string{"prepare", "--all", "--json"}, root); code == 0 || out != "" || !bytes.Equal(original, readSourceFixture(t, root, lockfile.FileName)) {
		t.Fatal("failed preparation changed lock or reported success")
	}
}

func TestMigrationManualOwnershipLocations(t *testing.T) {
	root := t.TempDir()
	writeVecI64ViewWorkspace(t, root, "module main;\nunsafe extern C fn void dispose(ptr mut void value);\nfn i32 main(){return 0;}")
	manifest := strings.Replace(string(readSourceFixture(t, root, "fairy.toml")), "language/21", "language/20", 1)
	writeWorkspaceFile(t, root, "fairy.toml", manifest)
	for _, mode := range []string{"--plan", "--apply"} {
		code, _, diag := runForTest([]string{"migrate", mode}, root)
		if code != ExitSourceDiagnostics || !strings.Contains(diag, "main.fy:2:") || !strings.Contains(diag, "@ffi_borrow") {
			t.Fatalf("%s: %d %s", mode, code, diag)
		}
		if string(readSourceFixture(t, root, "fairy.toml")) != manifest {
			t.Fatal("changed manifest")
		}
		for _, file := range []string{migrationBackup, "fairy.lock"} {
			if _, e := os.Stat(filepath.Join(root, file)); !os.IsNotExist(e) {
				t.Fatalf("unexpected %s: %v", file, e)
			}
		}
	}
}

func TestPrepareAllNoPartialPublication(t *testing.T) {
	root := t.TempDir()
	writeVecI64ViewWorkspace(t, root, "module main; fn i32 main(){return 0;}")
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/probe.c"]}`)
	writeWorkspaceFile(t, root, "native/probe.c", "#ifdef __OPTIMIZE__\n#error release_only_failure\n#endif\nint probe(void){return 0;}\n")
	if code, _, diag := runForTest([]string{"prepare", "--dry-run"}, root); code != 0 {
		t.Fatal(diag)
	}
	if code, _, diag := runForTest([]string{"lock"}, root); code != 0 {
		t.Fatal(diag)
	}
	before := readSourceFixture(t, root, "fairy.lock")
	code, out, diag := runForTest([]string{"prepare", "--all"}, root)
	if code != ExitBuildFailure || out != "" || !strings.Contains(diag, "release_only_failure") {
		t.Fatalf("%d %s %s", code, out, diag)
	}
	if !bytes.Equal(before, readSourceFixture(t, root, "fairy.lock")) {
		t.Fatal("published partial development lock")
	}
}

func TestPrepareNativeChangePreview(t *testing.T) {
	root := t.TempDir()
	writeVecI64ViewWorkspace(t, root, "module main; fn i32 main(){return 0;}")
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/probe.c"]}`)
	writeWorkspaceFile(t, root, "native/probe.c", "#include \"probe.h\"\nint probe(void){return VALUE;}\n")
	writeWorkspaceFile(t, root, "native/probe.h", "#define VALUE 0\n")
	prepareNativeProfile(t, root)
	before := readSourceFixture(t, root, "fairy.lock")
	writeWorkspaceFile(t, root, "native/probe.h", "#define VALUE 1\n")
	code, out, diag := runForTest([]string{"prepare", "--json", "--dry-run"}, root)
	var r preparationReport
	if code != 0 || json.Unmarshal([]byte(out), &r) != nil || r.Source != "matched" || r.Status != "would_update" || len(r.Native) != 2 {
		t.Fatalf("%d %s %s", code, out, diag)
	}
	for _, entry := range r.Native {
		if entry.Reason != "inputs_or_toolchain_changed" {
			t.Fatal(entry)
		}
	}
	if !bytes.Equal(before, readSourceFixture(t, root, "fairy.lock")) {
		t.Fatal("preview modified lock")
	}
}

func TestPrepareReportFailureKeepsPublicationState(t *testing.T) {
	root := t.TempDir()
	writeVecI64ViewWorkspace(t, root, "module main; fn i32 main(){return 0;}")
	for _, tc := range []struct{ args, state string }{
		{"prepare --dry-run --json", "unchanged, dry run"},
		{"prepare", "updated"},
		{"prepare --json", "unchanged"},
	} {
		var diag strings.Builder
		code := Run(strings.Fields(tc.args), root, failingWriter{}, &diag)
		if code != ExitInternalFailure || !strings.Contains(diag.String(), "fairy.lock "+tc.state) || !strings.Contains(diag.String(), ": write failed") {
			t.Fatalf("%s: %d %s", tc.args, code, diag.String())
		}
		path := filepath.Join(root, lockfile.FileName)
		if strings.Contains(tc.args, "--dry-run") {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("dry run left a lock: %v", err)
			}
		} else if doc, _, err := lockfile.Read(path); err != nil || len(doc.Native) == 0 {
			t.Fatalf("missing native lock: %v", err)
		}
	}
}
