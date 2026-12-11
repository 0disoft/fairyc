package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
)

func TestSDKContractCandidateMatchesBaseline(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, lockfile.FileName, "invalid workspace lock\n")
	for _, version := range []string{sdkstdlib.ContractBaselineVersion, sdkstdlib.CandidateVersion, sdkstdlib.Version} {
		t.Run(version, func(t *testing.T) {
			code, out, stderr := runForTest([]string{"experimental", "sdk-contract", version}, root)
			var report sdkContractReport
			if code != ExitSuccess || stderr != "" || json.Unmarshal([]byte(out), &report) != nil ||
				report.Schema != "fairyc.sdk-contract/v1" || report.Version != version || len(report.Bundles) != 4 {
				t.Fatalf("SDK contract: %d %.420s %s", code, out, stderr)
			}
			report.Version = ""
			canonical := preparationJSON(t, report)
			const want = "cf455daf3b387eccc0db2c8cccdf3b995eca9c77479c2c54a82e749dc746c95c"
			if got := fmt.Sprintf("%x", sha256.Sum256(canonical)); got != want {
				t.Fatalf("public contract or bundle digests changed: %s", got)
			}
			for _, module := range report.Modules {
				if module.Name != "std::bytes" {
					continue
				}
				if !slices.ContainsFunc(module.Exports, func(record sdkContractExport) bool {
					return record.Name == "HexDecodeError" && len(record.Variants) == 3 &&
						record.Variants[2].Name == "InvalidDigit" && slices.Equal(record.Variants[2].Fields, []sdkContractField{{"offset", "usize"}})
				}) {
					t.Fatal("error payload is missing from the public contract")
				}
				if slices.ContainsFunc(module.Exports, func(record sdkContractExport) bool {
					return record.Name == "Buffer" && len(record.Fields) != 0
				}) {
					t.Fatal("private resource fields leaked into the public contract")
				}
			}
		})
	}
	if got := readSourceFixture(t, root, lockfile.FileName); string(got) != "invalid workspace lock\n" {
		t.Fatal("SDK inspection changed the workspace lock")
	}
}

func TestSDKCandidateMigratesFourLockedBundles(t *testing.T) {
	const core = `
    var u8[4] output = [170; 4];
    assert(switch (bytes::decode_lower_hex(b"00xz", ref mut output[1..3])) {
        case .err(error): { switch (error) {
            case .OddLength: { false }
            case .OutputTooSmall: { false }
            case .InvalidDigit { .offset = offset }: { offset == 2 }
        } }
        case .ok(_): { false }
    });
    assert(bytes::equal(ref output, b"\xaa\xaa\xaa\xaa"));
    assert(bytes::decode_lower_hex(b"00ff", ref mut output[1..3]).is_ok);
    assert(bytes::equal(ref output, b"\xaa\x00\xff\xaa"));
`
	const jsonStep = `
    var u8[2] decoded = [165; 2];
    assert(switch (json::decode_string(b"\"abc\"", ref mut decoded)) {
        case .err(error): { if (error.offset == 4) { switch (error.kind) {
            case .Syntax: { false }
            case .UnexpectedEnd: { false }
            case .InvalidEscape: { false }
            case .InvalidUTF8: { false }
            case .ByteLimit: { false }
            case .TokenLimit: { false }
            case .DepthLimit: { false }
            case .SourceLength: { false }
            case .OutputTooSmall: { true }
        } } else { false } }
        case .ok(_): { false }
    });
    assert(bytes::equal(ref decoded, b"\xa5\xa5"));
`
	const vectorStep = `
    var vec::Vec<i32> values = vec::empty<i32>();
    assert(switch (vec::push_within_capacity<i32>(ref mut values, 42)) {
        case .err(original): { original == 42 }
        case .ok(_): { false }
    });
    assert(vec::len<i32>(ref values) == 0);
    assert(vec::reserve<i32>(ref mut values, 1).is_ok);
    assert(vec::push_within_capacity<i32>(ref mut values, 42).is_ok);
    assert(vec::len<i32>(ref values) == 1);
`
	for _, row := range []struct{ name, imports, probe, digest string }{
		{"core", "", core, "8cbec996c599ae19997a5411cc0053ec3bc39012e0b88c8b65a1d5ee3cb22cf9"},
		{"json", "import std::json as json;", core + jsonStep, "0f80d3b87ba4e85aa9cc3e66072bbfc779d3742c4ec58ececc3f6cc65075de82"},
		{"vector", "import std::vec as vec;", core + vectorStep, "f8aaa7779950f0460a8f2e06f4d9fbf2d92ff755cf36e4c5407f5837885a1db4"},
		{"json-vector", "import std::json as json; import std::vec as vec;", core + jsonStep + vectorStep, "3c5ca8f7ecf03a1d4a4c765e5abab78e2730005d7650db52877964fc372ef880"},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := "module main; import std::bytes as bytes; " + row.imports + "\nfn i32 main() {\n" + row.probe + "return 0;}\n"
			root := checkedIntegerConversionWorkspace(t, source).Root
			run := func(args ...string) string {
				t.Helper()
				code, out, stderr := runForTest(args, root)
				if code != ExitSuccess || stderr != "" {
					t.Fatalf("%v: %d %q %q", args, code, out, stderr)
				}
				return out
			}
			readSDK := func(version string) (lockfile.PackageRecord, []byte) {
				t.Helper()
				lock, data, err := lockfile.Read(filepath.Join(root, lockfile.FileName))
				if err != nil {
					t.Fatal(err)
				}
				for _, pkg := range lock.Packages {
					if pkg.PackageUID == sdkstdlib.PackageUID {
						if pkg.Version != version || pkg.SourceDigest != "fysrc1-sha256-"+row.digest ||
							pkg.RuntimeABI != sdkstdlib.RuntimeABI || pkg.SDKIdentity != sdkstdlib.SDKIdentity {
							t.Fatalf("unexpected pinned bundle: %+v", pkg)
						}
						return pkg, data
					}
				}
				t.Fatal("SDK package missing from lock")
				return lockfile.PackageRecord{}, nil
			}
			run("check")
			stable, defaultLock := readSDK(sdkstdlib.Version)
			run("experimental", "sdk-pin", sdkstdlib.ContractBaselineVersion)
			baseline, oldLock := readSDK(sdkstdlib.ContractBaselineVersion)
			run("check", "--locked")
			if !bytes.Equal(oldLock, readSourceFixture(t, root, lockfile.FileName)) {
				t.Fatal("locked baseline check rewrote the input lock")
			}
			run("experimental", "sdk-pin", sdkstdlib.CandidateVersion)
			candidate, newLock := readSDK(sdkstdlib.CandidateVersion)
			if candidate.ID == baseline.ID || candidate.SourceIdentity != baseline.SourceIdentity {
				t.Fatalf("candidate should have a new instance with the same content identity: %+v", candidate)
			}
			run("check", "--locked")
			if out := run("experimental", "sdk-pin", sdkstdlib.CandidateVersion); !strings.Contains(out, "lock unchanged") {
				t.Fatalf("pin should be idempotent: %s", out)
			}
			if !bytes.Equal(newLock, readSourceFixture(t, root, lockfile.FileName)) {
				t.Fatal("locked candidate commands rewrote the candidate lock")
			}
			run("experimental", "sdk-pin", sdkstdlib.Version)
			if stable.ID == baseline.ID || stable.ID == candidate.ID || stable.SourceIdentity != baseline.SourceIdentity ||
				!bytes.Equal(defaultLock, readSourceFixture(t, root, lockfile.FileName)) {
				t.Fatal("migration did not reproduce the default SDK lock")
			}
			run("check", "--locked")
			if _, err := cdriver.HostNativeTarget(); err == nil {
				run("run", "--locked")
				run("run", "--release", "--locked")
			}
			if !bytes.Equal(defaultLock, readSourceFixture(t, root, lockfile.FileName)) {
				t.Fatal("locked commands rewrote the stable SDK lock")
			}
			run("experimental", "sdk-pin", sdkstdlib.ContractBaselineVersion)
			if !bytes.Equal(oldLock, readSourceFixture(t, root, lockfile.FileName)) ||
				string(readSourceFixture(t, root, "src/main.fy")) != source {
				t.Fatal("return to SDK 0.9.0 did not reproduce the original inputs")
			}
		})
	}
}

func TestSDKCandidateRejectsStaleOrInvalidBaseline(t *testing.T) {
	const original = "module main; import std::bytes as bytes; fn i32 main() { return 0; }\n"
	root := checkedIntegerConversionWorkspace(t, original).Root
	if code, _, stderr := runForTest([]string{"check"}, root); code != ExitSuccess {
		t.Fatal(stderr)
	}
	writeWorkspaceFile(t, root, "src/main.fy", strings.Replace(original, "return 0", "return true", 1))
	pin := []string{"experimental", "sdk-pin", sdkstdlib.CandidateVersion}
	for _, tc := range []int{ExitPackageFailure, ExitSourceDiagnostics} {
		lock := readSourceFixture(t, root, lockfile.FileName)
		code, out, stderr := runForTest(pin, root)
		if code != tc || out != "" || stderr == "" || !bytes.Equal(lock, readSourceFixture(t, root, lockfile.FileName)) {
			t.Fatalf("pin failure did not preserve the lock: %d %q %q", code, out, stderr)
		}
		if tc == ExitPackageFailure {
			if code, _, stderr := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics {
				t.Fatalf("expected a fresh graph lock with a source error: %d %s", code, stderr)
			}
		}
	}
}
