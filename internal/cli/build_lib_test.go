package cli

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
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
	proveCABILibraryBundle(t, "")
}

func TestCABIInstalledBundle(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to test an extracted release compiler")
	}
	proveCABILibraryBundle(t, compiler)
}

func proveCABILibraryBundle(t *testing.T, compiler string) {
	t.Helper()
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	root := cABIExampleWorkspace(t)
	run := func(args ...string) publicCLIObservation {
		if compiler != "" {
			return observePublicCLI(t, root, compiler, args...)
		}
		var out, stderr bytes.Buffer
		code := Run(args, root, &out, &stderr)
		return publicCLIObservation{status: code, stdout: out.String(), stderr: stderr.String()}
	}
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
			flags := []string{"build-lib", "--locked", "--output", output,
				"--export", "selection::minimum=fairy_example_minimum",
				"--export", "selection::keep_value=fairy_example_keep_value"}
			if profile == "release" {
				flags = append(flags, "--release")
			}
			badFlags := append([]string(nil), flags...)
			badFlags[5] = "selection::absent=fairy_example_minimum"
			if got := run(badFlags...); got.status != ExitBuildFailure || got.stdout != "" {
				t.Fatalf("missing export: %+v", got)
			}
			if _, err := os.Stat(absolute); !os.IsNotExist(err) {
				t.Fatalf("failed export created an output: %v", err)
			}
			requirePublicCLIObservation(t, run(flags...), publicCLIObservation{
				stdout: "built library: " + output + " (" + string(id) + ", lock verified)\n",
			})
			artifact, err := os.ReadFile(absolute)
			if err != nil {
				t.Fatal(err)
			}
			if got := run(flags...); got.status != ExitBuildFailure || got.stdout != "" || !strings.Contains(got.stderr, "refusing to overwrite") {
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
			proveCABIConsumer(t, id, root, string(header), name, archive)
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
