package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/target"
)

func TestCABIInterfaceDiffWithoutWorkspace(t *testing.T) {
	root := t.TempDir()
	baseline := cabi.LibraryInterface{
		Schema: cabi.LibraryInterfaceSchema, ABI: cabi.StaticLibraryABI1, Target: target.X8664LinuxGNU,
		Functions: []cabi.LibraryFunction{{Symbol: "fairy_scalar", Result: cabi.LibraryType{C: "int32_t"}, Parameters: []cabi.LibraryType{}}},
		Records:   []cabi.LibraryRecord{},
	}
	write := func(name string, report cabi.LibraryInterface) {
		t.Helper()
		data, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		writeTestSource(t, root, name, string(data))
	}
	write("before.json", baseline)
	candidate := baseline
	candidate.Target = target.X8664WindowsMSVC
	write("other target.json", candidate)

	var output, stderr bytes.Buffer
	command := []string{"abi-diff", filepath.Join(root, "before.json"), "before.json"}
	if code := Run(command, root, &output, &stderr); code != ExitSuccess || output.String() != "C ABI unchanged\n" || stderr.Len() != 0 {
		t.Fatalf("compare outside a workspace: exit %d, stdout %q, stderr %q", code, output.String(), stderr.String())
	}
	output.Reset()
	command[2] = "other target.json"
	if code := Run(command, root, &output, &stderr); code != ExitInvalidInvocation || output.Len() != 0 ||
		!strings.Contains(stderr.String(), "targets differ") {
		t.Fatalf("compare different targets: exit %d, stdout %q, stderr %q", code, output.String(), stderr.String())
	}
}

func TestCABIInstalledInterfaceReport(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to verify ABI reports from a built compiler")
	}
	root := cABICopyExample(t, "c_byte_array_library", "records")
	source, err := os.ReadFile(filepath.Join(root, "src", "records.fy"))
	if err != nil {
		t.Fatal(err)
	}
	build := func(name, records, scalar string, report bool, extraExports ...string) *zip.ReadCloser {
		t.Helper()
		writeTestSource(t, root, "src/records.fy", records+"\n"+scalar+"\n")
		if got := observePublicCLI(t, root, compiler, "lock"); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("prepare lock: %+v", got)
		}
		if got := observePublicCLI(t, root, compiler, "check"); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("check locked fixture: %+v", got)
		}
		output := "build/" + name + ".zip"
		args := []string{"build-lib", "--locked", "--abi-byte-arrays", "--cmake", "--bundle-name", "packet", "--output", output,
			"--export", "records::wrap=fairy_wrap", "--export", "records::fingerprint=fairy_fingerprint"}
		if report {
			args = append(args, "--abi-report")
		}
		for _, export := range extraExports {
			args = append(args, "--export", export)
		}
		if got := observePublicCLI(t, root, compiler, args...); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("build %s: %+v", name, got)
		}
		bundle, err := zip.OpenReader(filepath.Join(root, filepath.FromSlash(output)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = bundle.Close() })
		return bundle
	}
	readMember := func(bundle *zip.ReadCloser, name string) []byte {
		t.Helper()
		data, err := fs.ReadFile(bundle, name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	extract := func(bundle *zip.ReadCloser, name string) []byte {
		t.Helper()
		data := readMember(bundle, "fairyc_packet_abi.json")
		writeTestSource(t, root, name+".json", string(data))
		return data
	}
	diff := func(candidate string, status int, output string) {
		t.Helper()
		requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, "abi-diff", "baseline.json", candidate+".json"),
			publicCLIObservation{status: status, stdout: output})
	}
	const scalar = "fn i32 fingerprint(i32 value) { return value; }"
	legacy := build("plain", string(source), scalar, false)
	baseline := build("baseline", string(source), scalar, true)
	if len(legacy.File) != 4 || len(baseline.File) != 5 {
		t.Fatalf("unexpected ZIP counts: plain %d, report %d", len(legacy.File), len(baseline.File))
	}
	for _, member := range []string{"fairyc_packet_library.json", "fairyc_packet_exports.h", "FairyC_packetConfig.cmake"} {
		if !bytes.Equal(readMember(legacy, member), readMember(baseline, member)) {
			t.Fatalf("ABI report changed %s", member)
		}
	}
	baselineData := extract(baseline, "baseline")
	profile, err := cabi.ReadLibraryInterface(bytes.NewReader(baselineData))
	if err != nil || profile.ABI != cabi.StaticLibraryABI3 || len(profile.Functions) != 2 || len(profile.Records) != 2 {
		t.Fatalf("baseline ABI report: %+v, %v", profile, err)
	}
	private := build("private", string(source), "fn i32 fingerprint(i32 value) { return value & internal_mask(); }\nfn i32 internal_mask() { return 1; }", true)
	if data := extract(private, "private"); !bytes.Equal(baselineData, data) {
		t.Fatal("editing a function body and private helper changed the public interface")
	}
	diff("private", ExitSuccess, "C ABI unchanged\n")

	signature := build("signature", string(source), "fn i64 fingerprint(i64 value) { return value; }", true)
	extract(signature, "signature")
	diff("signature", ExitABIIncompatible,
		"changed function fairy_fingerprint signature int32_t (int32_t) -> int64_t (int64_t)\nC ABI incompatible\n")

	array := build("array", strings.ReplaceAll(string(source), "u8[32]", "u8[17]"), scalar, true)
	extract(array, "array")
	diff("array", ExitABIIncompatible, strings.Join([]string{
		"changed record fairyc_packet_FairyDigest field 1 uint8_t[32] bytes @0 -> uint8_t[17] bytes @0",
		"changed record fairyc_packet_FairyDigest field 2 uint32_t generation @32 -> uint32_t generation @20",
		"changed record fairyc_packet_FairyDigest size/alignment 36/4 -> 24/4",
		"changed record fairyc_packet_FairyDigestEnvelope field 2 uint8_t format @36 -> uint8_t format @24",
		"changed record fairyc_packet_FairyDigestEnvelope size/alignment 40/4 -> 28/4",
		"C ABI incompatible", "",
	}, "\n"))
	additive := build("additive", string(source), scalar, true, "records::replace_kind=fairy_replace_kind")
	extract(additive, "additive")
	diff("additive", ExitSuccess, "added function fairy_replace_kind\nadded record fairyc_packet_FairyShortID\nC ABI compatible (additions only)\n")
	if got := observePublicCLI(t, root, compiler, "abi-diff", "additive.json", "baseline.json"); got.status != ExitABIIncompatible ||
		got.stdout != "removed function fairy_replace_kind\nremoved record fairyc_packet_FairyShortID\nC ABI incompatible\n" || got.stderr != "" {
		t.Fatalf("removed exports: %+v", got)
	}
	writeTestSource(t, root, "invalid.json", string(baselineData)+"{}")
	if got := observePublicCLI(t, root, compiler, "abi-diff", "baseline.json", "invalid.json"); got.status != ExitInvalidInvocation ||
		got.stdout != "" || !strings.Contains(got.stderr, "unexpected data") {
		t.Fatalf("malformed report: %+v", got)
	}

	const standalonePath = "build/standalone-report.zip"
	if got := observePublicCLI(t, root, compiler, "build-lib", "--locked", "--abi-report", "--output", standalonePath,
		"--export", "records::fingerprint=fairy_fingerprint"); got.status != ExitSuccess || got.stderr != "" {
		t.Fatalf("build a scalar library with a report: %+v", got)
	}
	standalone, err := zip.OpenReader(filepath.Join(root, filepath.FromSlash(standalonePath)))
	if err != nil {
		t.Fatal(err)
	}
	defer standalone.Close()
	data := readMember(standalone, "fairyc_abi.json")
	standaloneProfile, err := cabi.ReadLibraryInterface(bytes.NewReader(data))
	if err != nil || len(standalone.File) != 3 || standaloneProfile.ABI != cabi.StaticLibraryABI1 ||
		len(standaloneProfile.Functions) != 1 || len(standaloneProfile.Records) != 0 {
		t.Fatalf("standalone ABI report: %+v, %v", standaloneProfile, err)
	}
}
