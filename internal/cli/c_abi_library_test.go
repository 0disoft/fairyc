package cli

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

func cABIExampleWorkspace(t *testing.T) string {
	t.Helper()
	return cABICopyExample(t, "c_static_library", "selection")
}

func cABICopyExample(t *testing.T, directory, module string) string {
	t.Helper()
	root := t.TempDir()
	example := os.DirFS(filepath.Join("..", "..", "examples", directory))
	for _, name := range []string{"fairy.toml", "src/" + module + ".fy", "consumer.c"} {
		data, err := fs.ReadFile(example, name)
		if err != nil {
			t.Fatal(err)
		}
		writeTestSource(t, root, name, string(data))
	}
	return root
}

func cABIExampleProgram(t *testing.T, root, module string) (mir.Program, string) {
	t.Helper()
	workspace, _, err := loadWorkspaceWithLock(root, false)
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	program, code := checkWorkspaceMIR(workspace, workspaceCompilePolicy{stableDiagnostics: true}, "C ABI v1", &stderr)
	if code != ExitSuccess {
		t.Fatalf("check workspace: %d %s", code, &stderr)
	}
	rootID, err := workspace.RootPackageID()
	if err != nil {
		t.Fatal(err)
	}
	return program, hir.QualifiedModulePath(rootID, module) + "::"
}

func cABIExampleExports(prefix string) []cbackend.CABIExport {
	return []cbackend.CABIExport{
		{Function: prefix + "minimum", Symbol: "fairy_example_minimum"},
		{Function: prefix + "keep_value", Symbol: "fairy_example_keep_value"},
	}
}

func TestCABILibrarySubset(t *testing.T) {
	root := cABIExampleWorkspace(t)
	writeTestSource(t, root, "src/rejections.fy", "module rejections; fn i32 risky(i32 n){return n+1;} fn usize machine(usize n){return n;}")
	program, prefix := cABIExampleProgram(t, root, "selection")
	for _, profile := range []cbackend.Profile{cbackend.Stage0Profile(), cbackend.Stage0WindowsMSVCProfile()} {
		t.Run(string(profile.Target), func(t *testing.T) {
			exports := cABIExampleExports(prefix)
			library, err := cbackend.EmitCABILibrary(program, exports, profile)
			if err != nil {
				t.Fatal(err)
			}
			optIn, err := cbackend.EmitCABILibraryWithOptions(program, exports, profile, cbackend.CABILibraryOptions{Records: true})
			if err != nil || !reflect.DeepEqual(optIn, library) {
				t.Fatalf("opt-in changed the legacy scalar output: %v", err)
			}
			if library.HasRecordExports || !slices.Equal(library.ExportedSymbols, []string{"fairy_example_keep_value", "fairy_example_minimum"}) {
				t.Fatalf("unexpected scalar ABI metadata: %v, records %v", library.ExportedSymbols, library.HasRecordExports)
			}
			if !strings.Contains(library.Header, "int32_t fairy_example_minimum(int32_t arg0, int32_t arg1);") ||
				!strings.Contains(library.Header, "int64_t fairy_example_keep_value(int64_t arg0);") ||
				strings.Contains(library.Header, "lesser") || strings.Contains(library.Source, "int main(") {
				t.Fatalf("unexpected C ABI output:\n%s", library.Header)
			}
			reordered, err := cbackend.EmitCABILibrary(program, []cbackend.CABIExport{exports[1], exports[0]}, profile)
			if err != nil || !reflect.DeepEqual(reordered, library) {
				t.Fatalf("export order changed the ABI artifacts: %v", err)
			}
			rejections := strings.TrimSuffix(prefix, "selection::") + "rejections::"
			for _, test := range []struct {
				name string
				list []cbackend.CABIExport
			}{
				{"missing", []cbackend.CABIExport{{Function: prefix + "absent", Symbol: "fairy_absent"}}},
				{"trap", []cbackend.CABIExport{{Function: rejections + "risky", Symbol: "fairy_risky"}}},
				{"machine-width", []cbackend.CABIExport{{Function: rejections + "machine", Symbol: "fairy_machine"}}},
				{"duplicate-symbol", []cbackend.CABIExport{exports[0], {Function: exports[1].Function, Symbol: exports[0].Symbol}}},
				{"invalid-symbol", []cbackend.CABIExport{{Function: exports[0].Function, Symbol: "main"}}},
			} {
				t.Run(test.name, func(t *testing.T) {
					library, err := cbackend.EmitCABILibrary(program, test.list, profile)
					if err == nil || library.Header != "" || library.Source != "" {
						t.Fatalf("refusal published ABI output: %v", err)
					}
				})
			}
		})
	}
}

func TestCABIIndependentConsumer(t *testing.T) {
	if os.Getenv("FAIRYC_RUN_C_ABI") == "" {
		t.Skip("set FAIRYC_RUN_C_ABI to run the independent native C consumer")
	}
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	emissionProfile, _ := workspaceEmissionProfile(id)
	root := cABIExampleWorkspace(t)
	program, prefix := cABIExampleProgram(t, root, "selection")
	library, err := cbackend.EmitCABILibrary(program, cABIExampleExports(prefix), emissionProfile)
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []cdriver.Profile{cdriver.LowProfile, cdriver.OptimizedProfile} {
		t.Run(profile.Name, func(t *testing.T) {
			name, data, err := cdriver.BuildCABIArchive(id, os.Getenv("FAIRYC_C_ABI_CC"), profile, library)
			if err != nil {
				t.Fatal(err)
			}
			proveCABIConsumer(t, id, root, library.Header, name, data, "C ABI v1 consumer passed\n")
		})
	}
}

func proveCABIConsumer(t *testing.T, id target.ID, root, header, archiveName string, data []byte, want string) {
	t.Helper()
	proveCABIConsumerMode(t, id, root, header, archiveName, data, want, cdriver.C11ConsumerMode)
}

func proveCABIConsumerMode(t *testing.T, id target.ID, root, header, archiveName string, data []byte, want string, mode cdriver.ConsumerMode) {
	t.Helper()
	dir := t.TempDir()
	consumer, err := os.ReadFile(filepath.Join(root, "consumer.c"))
	if err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string][]byte{cbackend.CABIHeader: []byte(header), archiveName: data, "consumer.c": consumer} {
		if err := os.WriteFile(filepath.Join(dir, path), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var compiler, executable string
	var args, env []string
	if id == target.X8664WindowsMSVC {
		tc, err := cdriver.ResolveWindowsHostMSVC()
		if err != nil {
			t.Fatal(err)
		}
		compiler, env, executable = tc.Path, tc.Environment, "consumer.exe"
		args = []string{"/nologo", "/std:" + string(mode), "/W4", "/WX", "/MT", "consumer.c", archiveName, "/Fe:" + executable}
	} else {
		name := os.Getenv("FAIRYC_C_ABI_CONSUMER_CC")
		if name == "" {
			name = "gcc"
		}
		tc, err := cdriver.Resolve(id, name)
		if err != nil {
			t.Fatal(err)
		}
		compiler, executable = tc.Path, "consumer"
		args = []string{"-std=" + string(mode), "-Wall", "-Wextra", "-Werror", "consumer.c", archiveName, "-o", executable}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	link := exec.CommandContext(ctx, compiler, args...)
	link.Dir, link.Env = dir, env
	if output, err := link.CombinedOutput(); err != nil {
		t.Fatalf("link independent C consumer: %v\n%s", err, output)
	}
	got := observePublicCLI(t, dir, filepath.Join(dir, executable))
	if id == target.X8664WindowsMSVC {
		got.stdout = strings.ReplaceAll(got.stdout, "\r\n", "\n")
	}
	requirePublicCLIObservation(t, got, publicCLIObservation{stdout: want})
}
