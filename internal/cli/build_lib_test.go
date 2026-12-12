package cli

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/target"
)

func TestCABILibraryInvocation(t *testing.T) {
	root := cABIExampleWorkspace(t)
	for _, flags := range [][]string{
		{},
		{"--export", "selection::minimum=fairy_min"},
		{"--output", "output.zip", "--export", "selection::minimum=fairy_min"},
		{"--output", "build/library.lib", "--export", "selection::minimum=fairy_min"},
		{"--output", "build/library.zip", "--export", "minimum=fairy_min"},
		{"--output", "build/library.zip", "--export", "selection::minimum=fairy_min", "--bundle-name", "alpha"},
		{"--output", "build/library.zip", "--export", "selection::minimum=fairy_min", "--cmake", "--bundle-name", "bad/name"},
		{"--output", "build/library.zip", "--export", "selection::minimum=fairy_min", "--cmake", "--bundle-name", "Alpha"},
	} {
		var out, stderr bytes.Buffer
		if code := Run(append([]string{"build-lib"}, flags...), root, &out, &stderr); code != ExitInvalidInvocation || out.Len() != 0 {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q", flags, code, &out, &stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "build")); !os.IsNotExist(err) {
		t.Fatalf("invalid invocations touched build/: %v", err)
	}
}

func TestCABILibraryBundle(t *testing.T) {
	if os.Getenv("FAIRYC_RUN_C_ABI") == "" {
		t.Skip("set FAIRYC_RUN_C_ABI to verify native library bundles")
	}
	t.Run("scalar", func(t *testing.T) { proveCABILibraryBundle(t, "", false) })
	t.Run("record", func(t *testing.T) { proveCABILibraryBundle(t, "", true) })
}

func TestCABIInstalledBundle(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to test an extracted release compiler")
	}
	t.Run("scalar", func(t *testing.T) { proveCABILibraryBundle(t, compiler, false) })
	t.Run("record", func(t *testing.T) { proveCABILibraryBundle(t, compiler, true) })
}

func proveCABILibraryBundle(t *testing.T, compiler string, records bool) {
	t.Helper()
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	var root, want string
	var exports []cbackend.CABIExport
	if records {
		root = cABICopyExample(t, "c_record_library", "records")
		writeTestSource(t, root, "src/rejected.fy", cABIRejectedRecordSource)
		exports = cABIRecordExports("records::")
		want = "C ABI record consumer passed\n"
	} else {
		root = cABIExampleWorkspace(t)
		exports = cABIExampleExports("selection::")
		want = "C ABI v1 consumer passed\n"
	}
	run := func(args ...string) publicCLIObservation {
		if compiler != "" {
			return observePublicCLI(t, root, compiler, args...)
		}
		var out, stderr bytes.Buffer
		code := Run(args, root, &out, &stderr)
		return publicCLIObservation{status: code, stdout: out.String(), stderr: stderr.String()}
	}
	requirePublicCLIObservation(t, run("lock"), publicCLIObservation{stdout: "lock updated\n"})
	if got := run("check"); got.status != ExitSuccess {
		t.Fatalf("prepare lock: %+v", got)
	}
	lock, err := os.ReadFile(filepath.Join(root, "fairy.lock"))
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"development", "release"} {
		t.Run(profile, func(t *testing.T) {
			output := "build/" + profile + ".zip"
			absolute := filepath.Join(root, filepath.FromSlash(output))
			flags := []string{"build-lib", "--locked", "--output", output}
			if profile == "release" {
				flags = append(flags, "--release")
			}
			exportArgs := func(base []string, selections []cbackend.CABIExport) []string {
				args := slices.Clone(base)
				for _, item := range selections {
					args = append(args, "--export", item.Function+"="+item.Symbol)
				}
				return args
			}
			reject := func(label, diagnostic string, args []string) {
				t.Helper()
				if got := run(args...); got.status != ExitBuildFailure || got.stdout != "" || !strings.Contains(got.stderr, diagnostic) {
					t.Fatalf("%s: %+v", label, got)
				}
				if _, err := os.Stat(absolute); !os.IsNotExist(err) {
					t.Fatalf("%s created an output: %v", label, err)
				}
			}
			if records {
				reject("missing opt-in", "scalar", exportArgs(flags, exports))
				flags = append(flags, "--abi-records")
				for _, rejected := range []string{"plain", "nested", "array_field", "machine", "floating"} {
					reject(rejected, "C ABI v1", exportArgs(flags, []cbackend.CABIExport{
						{Function: "rejected::" + rejected, Symbol: "fairy_rejected"},
					}))
				}
			}
			reject("missing export", "is missing", exportArgs(flags, []cbackend.CABIExport{
				{Function: exports[0].Function + "_absent", Symbol: "fairy_absent"},
			}))
			goodFlags := exportArgs(flags, exports)
			requirePublicCLIObservation(t, run(goodFlags...), publicCLIObservation{
				stdout: "built library: " + output + " (" + string(id) + ", lock verified)\n",
			})
			artifact, err := os.ReadFile(absolute)
			if err != nil {
				t.Fatal(err)
			}
			if got := run(goodFlags...); got.status != ExitBuildFailure || got.stdout != "" || !strings.Contains(got.stderr, "refusing to overwrite") {
				t.Fatalf("existing bundle: %+v", got)
			}
			after, err := os.ReadFile(absolute)
			if err != nil || !bytes.Equal(artifact, after) {
				t.Fatalf("existing bundle changed: %v", err)
			}
			bundle, err := zip.NewReader(bytes.NewReader(artifact), int64(len(artifact)))
			if err != nil {
				t.Fatal(err)
			}
			name := "libfairyc_exports.a"
			if id == target.X8664WindowsMSVC {
				name = "fairyc_exports.lib"
			}
			if len(bundle.File) != 2 {
				t.Fatalf("bundle members: %d", len(bundle.File))
			}
			header, err := fs.ReadFile(bundle, cbackend.CABIHeader)
			if err != nil {
				t.Fatal(err)
			}
			archive, err := fs.ReadFile(bundle, name)
			if err != nil {
				t.Fatal(err)
			}
			proveCABIConsumer(t, id, root, string(header), name, archive, want)
		})
	}
	after, err := os.ReadFile(filepath.Join(root, "fairy.lock"))
	if err != nil || !bytes.Equal(lock, after) {
		t.Fatalf("locked library builds changed fairy.lock: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "build"))
	if err != nil || len(entries) != 2 {
		t.Fatalf("unexpected build output: %v %v", entries, err)
	}
}
