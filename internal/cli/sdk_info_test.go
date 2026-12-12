package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/target"
)

func TestSDKInfoJSONContract(t *testing.T) {
	root := t.TempDir()
	writeTestSource(t, root, "fairy.toml", "invalid manifest")
	writeTestSource(t, root, "fairy.lock", "invalid lock")
	args := []string{"sdk", "info", "--json"}
	code, stdout, stderr := runForTest(args, root)
	if code != ExitSuccess || stderr != "" || !strings.HasSuffix(stdout, "\n") {
		t.Fatalf("sdk info: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if code, again, stderr := runForTest(args, t.TempDir()); code != ExitSuccess || again != stdout || stderr != "" {
		t.Fatal("SDK information varies by workspace")
	}
	lock, err := os.ReadFile(filepath.Join(root, "fairy.lock"))
	if err != nil || string(lock) != "invalid lock" {
		t.Fatalf("SDK inspection touched the workspace lock: %q, %v", lock, err)
	}
	var report sdkInfoReport
	decoder := json.NewDecoder(strings.NewReader(stdout))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&report); err != nil {
		t.Fatal(err)
	}
	if report.Schema != "fairyc.sdk-info/v1" || report.SDKIdentity != "fairyc-sdk-stdlib/0" || report.Version != "2.0.0" ||
		report.LanguageRevision != "fairyc-language/21" || report.RuntimeABI != "fairyc-runtime/0" ||
		report.CoreDigest != "fysrc1-sha256-8e7c9d4285c1cce2ae664364931b9e36a0d5f9b7a1f39a987e5428ff11dfeb0e" ||
		report.WithVectorDigest != "fysrc1-sha256-2d3f03ef321455e554f241b62c25ca123e6540b0106142845b9887f5caa2781b" {
		t.Fatalf("SDK report identity differs: %.450s", stdout)
	}
	wantTargets := []sdkInfoTarget{
		{target.AArch64AppleDarwin, true, "not-recorded"},
		{target.AArch64LinuxGNU, true, "not-recorded"},
		{target.X8664LinuxGNU, false, "representative"},
		{target.X8664WindowsMSVC, false, "representative"},
	}
	if !slices.Equal(report.Targets, wantTargets) {
		t.Fatalf("SDK target evidence: %+v", report.Targets)
	}
	wantModules := []string{"std::alloc", "std::allocator", "std::bytes", "std::fs", "std::io", "std::json", "std::num", "std::process", "std::text", "std::vec"}
	if len(report.Modules) != len(wantModules) {
		t.Fatalf("SDK module count = %d", len(report.Modules))
	}
	for i, module := range report.Modules {
		want := wantModules[i]
		if module.Name != want || module.SourcePath != "std/"+strings.TrimPrefix(want, "std::")+".fy" || module.Optional != (want == "std::allocator" || want == "std::vec" || want == "std::json") {
			t.Fatalf("module %d: %s %s optional=%t", i, module.Name, module.SourcePath, module.Optional)
		}
		if len(module.Exports) == 0 || len(module.Targets) != len(wantTargets) {
			t.Fatalf("incomplete SDK module %q", module.Name)
		}
		for j, row := range module.Targets {
			if row.ID != wantTargets[j].ID || row.AdmittedForeignNames > row.DeclaredForeignNames {
				t.Fatalf("invalid admission for %s: %+v", module.Name, row)
			}
			if (wantTargets[j].OptIn || module.Name == "std::num") && row.AdmittedForeignNames != 0 {
				t.Fatalf("foreign names incorrectly admitted for %s: %+v", module.Name, row)
			}
			if (module.Name == "std::fs" || module.Name == "std::vec") && !wantTargets[j].OptIn && row.AdmittedForeignNames == 0 {
				t.Fatalf("missing native runtime admissions for %s: %+v", module.Name, row)
			}
		}
		for _, exported := range module.Exports {
			if !strings.HasPrefix(exported.Signature, "pub ") || exported.Effects == nil || strings.HasSuffix(exported.Name, "_raw") {
				t.Fatalf("invalid public declaration in %s: %+v", module.Name, exported)
			}
		}
	}
	requireExport := func(module, name, signature, effect string) {
		t.Helper()
		for _, row := range report.Modules {
			if row.Name != module {
				continue
			}
			for _, declaration := range row.Exports {
				if declaration.Name == name && declaration.Signature == signature &&
					(effect == "" && len(declaration.Effects) == 0 || slices.Equal(declaration.Effects, []string{effect})) {
					return
				}
			}
		}
		t.Fatalf("missing export %s::%s with signature %q and effect %q", module, name, signature, effect)
	}
	requireExport("std::fs", "read_dir_utf8", "pub fn Result<ReadDir, FileError> read_dir_utf8(ref str path)", "filesystem")
	requireExport("std::fs", "remove_file_utf8", "pub fn Result<i32, FileError> remove_file_utf8(ref str path)", "filesystem")
	requireExport("std::fs", "save_file_utf8", "pub fn Result<i32, FileSaveError> save_file_utf8(ref str destination, ref str staging, ref u8[] data)", "filesystem")
	requireExport("std::fs", "error_kind", "pub fn FileErrorKind error_kind(FileError error)", "")
	requireExport("std::fs", "record_reader", "pub fn RecordReader record_reader(u8 delimiter, usize maximum)", "")
	requireExport("std::fs", "read_record", "pub fn Result<RecordRead, ReadRecordError> read_record( ref mut RecordReader reader, ref mut File file, ref mut u8[] scratch, ref mut u8[] output )", "filesystem")
	requireExport("std::num", "parse_i64_decimal", "pub fn Result<i64, ParseI64Error> parse_i64_decimal(ref u8[] raw)", "")
	requireExport("std::num", "format_i64_decimal", "pub fn Result<usize, FormatI64Error> format_i64_decimal(i64 value, ref mut u8[] output)", "")
	requireExport("std::text", "validate_utf8_detailed", "pub fn Result<ref str, UTF8Error> validate_utf8_detailed(ref u8[] value)", "")
	requireExport("std::vec", "Vec", "pub resource Vec<T>", "")
	requireExport("std::vec", "push_within_capacity", "pub fn Result<usize, T> push_within_capacity<T>(ref mut Vec<T> value, T element)", "")
}

func TestSDKInfoInvocation(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{{"sdk"}, {"sdk", "info"}, {"sdk", "info", "--json", "--json"}, {"sdk", "list"}} {
		code, stdout, stderr := runForTest(args, root)
		if code != ExitInvalidInvocation || stdout != "" || !strings.Contains(stderr, "sdk info --json") {
			t.Fatalf("%v: exit=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
	for _, args := range [][]string{{"sdk", "--help"}, {"sdk", "info", "-h"}} {
		code, stdout, stderr := runForTest(args, root)
		if code != ExitSuccess || !strings.Contains(stdout, "  fairyc sdk info --json\n") || stderr != "" {
			t.Fatalf("%v: exit=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
	var stderr bytes.Buffer
	if code := Run([]string{"sdk", "info", "--json"}, root, failingWriter{}, &stderr); code != ExitInternalFailure || !strings.Contains(stderr.String(), "write output failed") {
		t.Fatalf("output failure: exit=%d stderr=%q", code, stderr.String())
	}
}
