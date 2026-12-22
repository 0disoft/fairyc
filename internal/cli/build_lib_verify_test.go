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
	"github.com/0disoft/fairyc/internal/target"
)

func TestCABIVerifiedBundle(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to verify a built compiler")
	}
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	root := cABICopyExample(t, "c_byte_array_library", "records")
	if got := observePublicCLI(t, root, compiler, "lock"); got.status != ExitSuccess || got.stderr != "" {
		t.Fatalf("prepare lock: %+v", got)
	}
	if got := observePublicCLI(t, root, compiler, "check"); got.status != ExitSuccess || got.stderr != "" {
		t.Fatalf("check locked fixture: %+v", got)
	}
	lockPath := filepath.Join(root, "fairy.lock")
	lock, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, named := range []bool{false, true} {
		stem, memberCount := "fairyc", 4
		args := []string{"build-lib", "--locked", "--abi-byte-arrays", "--verify-bundle",
			"--export", "records::wrap=fairy_wrap", "--export", "records::replace_kind=fairy_replace"}
		if named {
			stem, memberCount = "fairyc_packet", 6
			args = append(args, "--cmake", "--bundle-name", "packet", "--abi-report", "--release")
		}
		output := "build/" + stem + ".zip"
		requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, append(args, "--output", output)...),
			publicCLIObservation{stdout: "built library: " + output + " (" + string(id) + ", lock verified)\n"})
		bundle, err := zip.OpenReader(filepath.Join(root, filepath.FromSlash(output)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = bundle.Close() })
		read := func(name string) []byte {
			t.Helper()
			data, err := fs.ReadFile(bundle, name)
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
		var receipt cABIBundleVerification
		if err := json.Unmarshal(read(stem+"_verification.json"), &receipt); err != nil {
			t.Fatal(err)
		}
		wantArchive := "lib" + stem + "_exports.a"
		if id == target.X8664WindowsMSVC {
			wantArchive = stem + "_exports.lib"
		}
		if len(bundle.File) != memberCount || receipt.Schema != "fairyc.c-library-verification/v1" ||
			receipt.ABI != cbackend.CABIByteArrayRecordABI || receipt.Target != id ||
			!slices.Equal(receipt.Symbols, []string{"fairy_replace", "fairy_wrap"}) ||
			receipt.Header.Path != stem+"_exports.h" || receipt.Archive.Path != wantArchive || receipt.ABIReport.Path != stem+"_abi.json" {
			t.Fatalf("unexpected verification receipt: %+v", receipt)
		}
		for _, file := range []nativeInputDigest{receipt.Header, receipt.Archive, receipt.ABIReport} {
			if want := fmt.Sprintf("%x", sha256.Sum256(read(file.Path))); file.SHA256 != want {
				t.Fatalf("%s digest = %s, want %s", file.Path, file.SHA256, want)
			}
		}
	}
	if after, err := os.ReadFile(lockPath); err != nil || !bytes.Equal(after, lock) {
		t.Fatalf("verified builds changed fairy.lock: %v", err)
	}
}

func TestCABIVerificationRejectsInconsistentInputs(t *testing.T) {
	root := cABICopyExample(t, "c_byte_array_library", "records")
	program, prefix := cABIExampleProgram(t, root, "records")
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	profile, _ := workspaceEmissionProfile(id)
	exports := cABIByteArrayExports(prefix)
	library, err := cbackend.EmitCABILibraryWithOptions(program, exports, profile, cbackend.CABILibraryOptions{ByteArrays: true, Report: true})
	if err != nil {
		t.Fatal(err)
	}
	report, err := cABIInterfaceMember(library)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cABIInterfaceAssertions(id, library, exports[:1], report.data); err == nil || !strings.Contains(err.Error(), "requested exports") {
		t.Fatalf("accepted different requested exports: %v", err)
	}
	t.Run("native", func(t *testing.T) {
		if os.Getenv("FAIRYC_RUN_C_ABI") != "1" {
			t.Skip("set FAIRYC_RUN_C_ABI to verify native failures")
		}
		assertions, err := cABIInterfaceAssertions(id, library, exports, report.data)
		if err != nil {
			t.Fatal(err)
		}
		headerMismatch := library
		headerMismatch.Header = strings.Replace(library.Header, "uint8_t bytes[UINT64_C(32)]", "uint8_t bytes[UINT64_C(31)]", 1)
		if headerMismatch.Header == library.Header {
			t.Fatal("fixture does not contain the expected array")
		}
		if _, _, err := cdriver.BuildVerifiedCABIArchive(id, os.Getenv("FAIRYC_C_ABI_CC"), cdriver.LowProfile, headerMismatch, assertions); err == nil || !strings.Contains(err.Error(), "compile C library") {
			t.Fatalf("accepted mismatched header field type: %v", err)
		}
		archiveMismatch := library
		archiveMismatch.Source = strings.Replace(library.Source, " fairy_bytes_wrap(", " fairy_renamed(", 1)
		if archiveMismatch.Source == library.Source {
			t.Fatal("fixture does not contain the expected wrapper")
		}
		if _, _, err := cdriver.BuildVerifiedCABIArchive(id, os.Getenv("FAIRYC_C_ABI_CC"), cdriver.LowProfile, archiveMismatch, assertions); err == nil ||
			!strings.Contains(err.Error(), "do not match requested exports") {
			t.Fatalf("accepted mismatched archive exports: %v", err)
		}
	})
}
