package cli

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

//go:embed testdata/sdk/json_cursor.fy
var sdkJSONCursorFixture string

func TestSDKJSONCursorNative(t *testing.T) {
	runSDKNativeFixture(t, sdkJSONCursorFixture)
}

func TestSDKJSONRetainedLocks(t *testing.T) {
	const fixture = "testdata/compatibility/sdk-0.8.0-json"
	for _, variant := range []struct {
		name   string
		vector bool
	}{
		{"json", false},
		{"json-vector", true},
	} {
		t.Run(variant.name, func(t *testing.T) {
			lock, err := os.ReadFile("testdata/compatibility/sdk-0.8.0-" + variant.name + ".lock")
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
				t.Fatal(err)
			}
			writeTestSource(t, root, "fairy.lock", string(lock))
			if variant.vector {
				writeTestSource(t, root, "src/vector.fy", "module vector; import std::vec as vec;\n")
			}
			if code, _, diag := runForTest([]string{"migrate", "--apply"}, root); code != 0 {
				t.Fatal(diag)
			}
			if code, output, err := runForTest([]string{"check", "--locked"}, root); code != ExitSuccess || !strings.HasSuffix(output, "lock verified\n") || err != "" {
				t.Fatalf("locked check: exit=%d stdout=%q stderr=%q", code, output, err)
			}
			if _, err := cdriver.HostNativeTarget(); err != nil {
				t.Skip(err)
			}
			for _, flags := range [][]string{nil, {"--release"}} {
				if runtime.GOOS != "windows" {
					prepareNativeProfile(t, root, flags...)
				}
				args, _ := nativeProofCommand(t, root, "run", flags...)
				if code, output, err := runForTest(args, root); code != ExitSuccess || output != "" || err != "" {
					t.Fatalf("%v: exit=%d stdout=%q stderr=%q", args, code, output, err)
				}
			}
		})
	}
}

func TestSDKJSONOptionalLocks(t *testing.T) {
	for _, test := range []struct {
		label, imports string
		modules        sdkstdlib.OptionalModules
	}{
		{"json", "import std::json as json;", sdkstdlib.JSONModule},
		{"all", "import std::allocator as alloc; import std::json as json; import std::vec as vec;", sdkstdlib.AllOptionalModules},
		{"json-and-vector", "import std::json as json; import std::vec as vec;", sdkstdlib.JSONModule | sdkstdlib.VectorModule},
	} {
		t.Run(test.label, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, preview6FileSearch()); err != nil {
				t.Fatal(err)
			}
			source := "module main; " + test.imports + " fn i32 main() {return 0;}"
			writeTestSource(t, root, "src/main.fy", source)
			if code, _, err := runForTest([]string{"migrate", "--apply"}, root); code != ExitSuccess {
				t.Fatal(err)
			}
			document, locked, err := lockfile.Read(filepath.Join(root, lockfile.FileName))
			if err != nil {
				t.Fatal(err)
			}
			definition, err := sdkstdlib.LoadWithModules(sdkstdlib.Version, test.modules)
			if err != nil {
				t.Fatal(err)
			}
			pin, err := document.SDKPin()
			if err != nil || pin == nil || pin.Version != sdkstdlib.Version || pin.Digest != definition.Digest {
				t.Fatalf("SDK pin = %+v, %v, want %v", pin, err, definition.Digest)
			}
			if code, _, err := runForTest([]string{"check", "--locked"}, root); code != ExitSuccess {
				t.Fatal(err)
			}
			// A real editor overlay can replace the import shape without writing the on-disk pin.
			const vectorSource = "module main; import std::vec as vec; fn i32 main() {return 0;}"
			overlay := map[string][]byte{filepath.Join(root, "src", "main.fy"): []byte(vectorSource)}
			workspace, _, err := workspaceloader.LoadEditorSyntaxWithSDKPin(t.Context(), root, overlay, nil, func() (*sdkstdlib.Pin, error) { return pin, nil })
			if err != nil {
				t.Fatal(err)
			}
			if owners, err := workspace.SDKStorageOwners(); err != nil || len(owners) != 1 {
				t.Fatalf("editor vector authority = %v, %v", owners, err)
			}
			writeTestSource(t, root, "src/main.fy", vectorSource)
			if code, _, err := runForTest([]string{"check", "--locked"}, root); code == ExitSuccess || !strings.Contains(err, "SDK") {
				t.Fatalf("changed imports accepted by locked check: exit=%d stderr=%q", code, err)
			}
			if current, err := os.ReadFile(filepath.Join(root, lockfile.FileName)); err != nil || !bytes.Equal(current, locked) {
				t.Fatalf("locked operations changed the lock: %v", err)
			}
		})
	}

	root := t.TempDir()
	if err := os.CopyFS(root, preview6FileSearch()); err != nil {
		t.Fatal(err)
	}
	writeTestSource(t, root, lockfile.FileName, string(fileSearchLock(t, "sdk-0.7.0")))
	writeTestSource(t, root, "tests/json.fy", "module tests::json; import std::json as json;")
	if _, _, err := loadWorkspaceWithLock(root, true); err == nil {
		t.Fatal("old lock must be migrated")
	}
	if _, err := sdkstdlib.LoadWithModules("0.7.0", sdkstdlib.JSONModule); err == nil || !strings.Contains(err.Error(), "does not bundle std::json") {
		t.Fatal("retained SDK offered JSON", err)
	}
	if code, _, err := runForTest([]string{"migrate", "--apply"}, root); code != ExitSuccess {
		t.Fatal(err)
	}
	workspace, _, err := loadWorkspaceWithLock(root, true)
	if err != nil {
		t.Fatal(err)
	}
	overlay, err := workspaceloader.WithRootTests(workspace)
	if err != nil {
		t.Fatal(err)
	}
	core, _ := workspace.Package(sdkstdlib.PackagePath)
	extended, _ := overlay.Package(sdkstdlib.PackagePath)
	if core.Digest == extended.Digest || core.Manifest.Package.Version != extended.Manifest.Package.Version {
		t.Fatal("test overlay must add JSON without changing the chosen SDK version")
	}
}
