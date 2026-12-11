package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestCABISharedLibraryCMake(t *testing.T) {
	if !onLinuxAMD64() {
		t.Skip("requires the Linux AMD64 shared library toolchain")
	}
	for _, name := range []string{"", "sample"} {
		t.Run("bundle-"+name, func(t *testing.T) {
			root := cABIExampleWorkspace(t)
			const output = "build/selection.zip"
			args := []string{"build-lib", "--shared", "--cmake", "--output", output,
				"--export", "selection::minimum=fairy_example_minimum",
				"--export", "selection::keep_value=fairy_example_keep_value"}
			if name != "" {
				args = append(args, "--bundle-name", name, "--release", "--abi-records", "--export", "pairs::swap=fairy_swap")
				writeTestSource(t, root, "src/pairs.fy", `module pairs;
@repr(C) struct Pair { i32 left; i32 right; }
fn Pair swap(Pair input) { return Pair{.left=input.right, .right=input.left}; }
`)
			}
			if got := fixtureCLI(root, args...); got.status != ExitSuccess {
				t.Fatalf("build: %+v", got)
			}
			data := readSourceFixture(t, root, output)
			t.Run("offline", func(t *testing.T) {
				t.Setenv("PATH", "")
				if got := fixtureCLI(root, "verify-library", output, "--expected-sha256", fmt.Sprintf("%x", sha256.Sum256(data))); got.status != ExitSuccess {
					t.Fatalf("verify: %+v", got)
				}
			})
			z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			if len(z.File) != 6 {
				t.Fatalf("got %d members", len(z.File))
			}
			unpack := filepath.Join(root, "unpacked")
			var members []cABILibraryMember
			for _, file := range z.File {
				contents, err := fs.ReadFile(z, file.Name)
				if err != nil {
					t.Fatal(err)
				}
				members = append(members, cABILibraryMember{file.Name, contents})
				writeTestSource(t, unpack, file.Name, string(contents))
			}
			pkg, metaName := cABICMakeNames(name)
			var meta cABISharedCMakeMetadata
			if err := decodeLibraryObject(readSourceFixture(t, unpack, metaName), &meta); err != nil {
				t.Fatal(err)
			}
			library := cbackend.CABILibrary{BundleName: name}
			so := cdriver.CABISharedLibraryName(library.ArchiveStem())
			if meta.Schema != cABISharedCMakeSchema || meta.Loader.SONAME != so || meta.Library != so ||
				meta.Records != (name != "") || meta.Header != library.HeaderName() {
				t.Fatalf("metadata: %+v", meta)
			}
			loader, err := cdriver.VerifyCABISharedLibrary(readSourceFixture(t, unpack, so), so, meta.Symbols)
			if err != nil || !slices.Equal(loader.Needed, meta.Loader.Needed) {
				t.Fatalf("ELF: %+v, %v", loader, err)
			}
			testSharedCMakeTampering(t, members, cABIVerificationName(name))
			t.Run("consumer", func(t *testing.T) {
				cmake := os.Getenv("FAIRYC_CMAKE")
				if cmake == "" {
					t.Skip("set FAIRYC_CMAKE to run the CMake consumer")
				}
				moved := filepath.Join(root, "relocated bundle")
				if err := os.Rename(unpack, moved); err != nil {
					t.Fatal(err)
				}
				example := string(readSourceFixture(t, filepath.Join("..", "..", "examples", "c_static_library"), "CMakeLists.txt"))
				checks := fmt.Sprintf(`
find_package(FairyC CONFIG REQUIRED)
get_target_property(soname FairyC::Exports IMPORTED_SONAME)
get_target_property(exports FairyC::Exports FAIRYC_EXPORTED_SYMBOLS)
get_target_property(needed FairyC::Exports FAIRYC_NEEDED)
if(NOT kind STREQUAL "SHARED_LIBRARY" OR NOT soname STREQUAL "%s" OR
    NOT exports STREQUAL "%s" OR NOT needed STREQUAL "%s")
  message(FATAL_ERROR "Shared target properties differ from the ELF")
endif()
`, so, strings.Join(meta.Symbols, ";"), strings.Join(loader.Needed, ";"))
				writeTestSource(t, root, "CMakeLists.txt", strings.ReplaceAll(example+checks, "FairyC", pkg))
				writeTestSource(t, root, "consumer.c", strings.ReplaceAll(string(readSourceFixture(t, root, "consumer.c")), cbackend.CABIHeader, library.HeaderName()))
				for _, command := range [][]string{
					{"-S", ".", "-B", "out", "-D" + pkg + "_DIR=" + moved},
					{"--build", "out"},
					{"--install", "out", "--prefix", filepath.Join(root, "install")},
				} {
					if log, err := runCABIConsumerCMake(t, cmake, root, command...); err != nil {
						t.Fatalf("%v: %v\n%s", command, err, log)
					}
				}
				if err := os.Rename(moved, unpack); err != nil {
					t.Fatal(err)
				}
				dest := filepath.Join(root, "moved install")
				if err := os.Rename(filepath.Join(root, "install"), dest); err != nil {
					t.Fatal(err)
				}
				t.Setenv("LD_LIBRARY_PATH", "")
				requirePublicCLIObservation(t, observePublicCLI(t, root, filepath.Join(dest, "bin", "consumer")), publicCLIObservation{stdout: "C ABI v1 consumer passed\n"})
			})
		})
	}
}

func testSharedCMakeTampering(t *testing.T, members []cABILibraryMember, receiptName string) {
	t.Helper()
	index := func(name string) int {
		i := slices.IndexFunc(members, func(m cABILibraryMember) bool { return m.name == name })
		if i < 0 {
			t.Fatalf("missing %s", name)
		}
		return i
	}
	r := index(receiptName)
	for i := range 2 {
		var receipt cABISharedVerification
		if err := json.Unmarshal(members[r].data, &receipt); err != nil || len(receipt.CMake) != 2 {
			t.Fatalf("receipt: %+v %v", receipt, err)
		}
		changed := slices.Clone(members)
		j := index(receipt.CMake[i].Path)
		changed[j].data = bytes.ReplaceAll(changed[j].data, []byte(receipt.Loader.SONAME), []byte("wrong.so"))
		receipt.CMake[i].SHA256 = fmt.Sprintf("%x", sha256.Sum256(changed[j].data))
		changed[r].data = preparationJSON(t, receipt)
		if _, err := verifyCABILibraryZIP(writeVerificationTestZIP(t, changed)); err == nil || !strings.Contains(err.Error(), "differs from the verified interface and ELF") {
			t.Fatalf("rewritten %s and receipt: %v", changed[j].name, err)
		}
	}
}
