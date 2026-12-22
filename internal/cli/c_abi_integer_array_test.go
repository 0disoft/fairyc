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

func cABIIntegerArrayExports(prefix string) []cbackend.CABIExport {
	return []cbackend.CABIExport{
		{Function: prefix + "replace_marker", Symbol: "fairy_words_replace_marker"},
		{Function: prefix + "replace_flags", Symbol: "fairy_readings_replace_flags"},
		{Function: prefix + "wrap", Symbol: "fairy_integer_arrays_wrap"},
	}
}

func TestCABIIntegerArrayRecords(t *testing.T) {
	root := cABICopyExample(t, "c_integer_array_library", "records")
	writeTestSource(t, root, "src/rejections.fy", `module rejections;
@repr(C) struct Other { u32[3] values; }
fn Other other(Other value) { return value; }
fn i32[3] bare(i32[3] value) { return value; }
`)
	program, prefix := cABIExampleProgram(t, root, "records")
	for _, profile := range []cbackend.Profile{cbackend.Stage0Profile(), cbackend.Stage0WindowsMSVCProfile()} {
		for _, options := range []cbackend.CABILibraryOptions{{}, {Records: true}, {NestedRecords: true}, {ByteArrays: true}} {
			if _, err := cbackend.EmitCABILibraryWithOptions(program, cABIIntegerArrayExports(prefix), profile, options); err == nil {
				t.Fatalf("ABI %s admitted the v4 exports on %s", options.Version(), profile.Target)
			}
		}
		options := cbackend.CABILibraryOptions{IntegerArrays: true, Report: true}
		library, err := cbackend.EmitCABILibraryWithOptions(program, cABIIntegerArrayExports(prefix), profile, options)
		if err != nil {
			t.Fatal(err)
		}
		if library.ABI != cbackend.CABIIntegerArrayABI ||
			!strings.Contains(library.Header, "uint16_t words[UINT64_C(3)];") ||
			!strings.Contains(library.Header, "int32_t values[UINT64_C(3)];") {
			t.Fatalf("wrong ABI or C array member: %s\n%s", library.ABI, library.Header)
		}
		for _, item := range []string{"other", "bare"} {
			function := strings.TrimSuffix(prefix, "records::") + "rejections::" + item
			exports := []cbackend.CABIExport{{Function: function, Symbol: "fairy_rejected"}}
			if _, err := cbackend.EmitCABILibraryWithOptions(program, exports, profile, options); err == nil || !strings.Contains(err.Error(), "C ABI v4") {
				t.Fatalf("ABI v4 admitted %s or returned an unrelated error: %v", item, err)
			}
		}
	}
}

func TestCABIInstalledIntegerArrayBundle(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to verify a built compiler")
	}
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	root := cABICopyExample(t, "c_integer_array_library", "records")
	sourcePath := filepath.Join(root, "src", "records.fy")
	source, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	build := func(label string) *zip.ReadCloser {
		t.Helper()
		if got := observePublicCLI(t, root, compiler, "lock"); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("prepare lock: %+v", got)
		}
		if got := observePublicCLI(t, root, compiler, "check"); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("check locked fixture: %+v", got)
		}
		lockFile := filepath.Join(root, "fairy.lock")
		lock, err := os.ReadFile(lockFile)
		if err != nil {
			t.Fatal(err)
		}
		output := "build/" + label + ".zip"
		args := []string{"build-lib", "--locked", "--release", "--abi-integer-arrays", "--verify-bundle", "--output", output}
		for _, export := range cABIIntegerArrayExports("records::") {
			args = append(args, "--export", export.Function+"="+export.Symbol)
		}
		requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, args...),
			publicCLIObservation{stdout: "built library: " + output + " (" + string(id) + ", lock verified)\n"})
		if after, err := os.ReadFile(lockFile); err != nil || !bytes.Equal(lock, after) {
			t.Fatalf("locked v4 build changed fairy.lock: %v", err)
		}
		bundle, err := zip.OpenReader(filepath.Join(root, filepath.FromSlash(output)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = bundle.Close() })
		return bundle
	}
	read := func(bundle *zip.ReadCloser, name string) []byte {
		t.Helper()
		data, err := fs.ReadFile(bundle, name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	before := build("before")
	archiveName := "libfairyc_exports.a"
	if id == target.X8664WindowsMSVC {
		archiveName = "fairyc_exports.lib"
	}
	header, archive := read(before, cbackend.CABIHeader), read(before, archiveName)
	for _, mode := range []cdriver.ConsumerMode{cdriver.C11ConsumerMode, cdriver.C17ConsumerMode} {
		t.Run(string(mode), func(t *testing.T) {
			proveCABIConsumerMode(t, id, root, string(header), archiveName, archive, "C ABI integer array consumer passed\n", mode)
		})
	}
	edited := strings.ReplaceAll(string(source), "u16[3]", "u16[2]")
	writeTestSource(t, root, "src/records.fy", edited)
	after := build("after")
	writeTestSource(t, root, "before.json", string(read(before, "fairyc_abi.json")))
	writeTestSource(t, root, "after.json", string(read(after, "fairyc_abi.json")))
	diff := observePublicCLI(t, root, compiler, "abi-diff", "before.json", "after.json")
	if diff.status != ExitABIIncompatible || diff.stderr != "" ||
		!strings.Contains(diff.stdout, "changed record FairyWords field 1 uint16_t[3] words @0 -> uint16_t[2] words @0\n") {
		t.Fatalf("ABI diff did not report the array length change: %+v", diff)
	}
}
