package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestVerifyLibraryInvocation(t *testing.T) {
	root := t.TempDir()
	digest := strings.Repeat("9", 64)
	for _, args := range [][]string{
		{}, {""}, {"--expected-sha256", digest}, {"bundle.zip", "other.zip"},
		{"bundle.zip", "--expected-sha256"}, {"bundle.zip", "--expected-sha256", "invalid"},
		{"bundle.zip", "--expected-sha256", digest, "--expected-sha256", digest},
	} {
		code, stdout, stderr := runForTest(append([]string{"verify-library"}, args...), root)
		if code != ExitInvalidInvocation || stdout != "" || stderr == "" {
			t.Fatalf("arguments %q: %d, %q, %q", args, code, stdout, stderr)
		}
	}
	for _, path := range []string{"missing.zip", "."} {
		code, stdout, stderr := runForTest([]string{"verify-library", path}, root)
		if code != ExitLibraryVerificationFailure || stdout != "" || stderr == "" {
			t.Fatalf("input %q: %d, %q, %q", path, code, stdout, stderr)
		}
	}
}

func TestVerifyLibraryRejectsInvalidZIPMembers(t *testing.T) {
	for _, tc := range []struct {
		name    string
		members []cABILibraryMember
		want    string
	}{
		{"no receipt", []cABILibraryMember{{name: "header.h"}}, "expected four"},
		{"path", []cABILibraryMember{{name: "../header.h"}, {name: "one"}, {name: "two"}, {name: "three"}}, "invalid bundle member"},
		{"duplicate", []cABILibraryMember{{name: "header.h"}, {name: "header.h"}, {name: "two"}, {name: "three"}}, "duplicate bundle member"},
		{"receipt alias", []cABILibraryMember{{name: "fairyc_verification.json"}, {name: "fairyc_packet_verification.json"}, {name: "two"}, {name: "three"}}, "multiple bundle verification receipts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := verifyCABILibraryZIP(writeVerificationTestZIP(t, tc.members)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

func TestVerifyLibraryDirectoryFraming(t *testing.T) {
	for _, count := range []int{4, 6} {
		members := make([]cABILibraryMember, count)
		for index := range members {
			members[index].name = fmt.Sprintf("member%d.txt", index)
		}
		data := writeVerificationTestZIP(t, members)
		if err := checkLibraryZIPDirectory(data); err != nil {
			t.Fatalf("regular %d-member directory: %v", count, err)
		}
		end := len(data) - 22
		start := int(binary.LittleEndian.Uint32(data[end+16:]))
		directory := data[start:end]
		if err := checkLibraryZIPDirectoryEntries(directory, count-1); err == nil {
			t.Fatal("accepted data after the expected directory entries")
		}
		if err := checkLibraryZIPDirectoryEntries(directory, count+1); err == nil {
			t.Fatal("accepted missing directory entry")
		}
		if err := checkLibraryZIPDirectoryEntries(directory[:len(directory)-1], count); err == nil {
			t.Fatal("accepted truncated directory entry")
		}
	}
}

func TestCABIInstalledLibraryVerification(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to verify installed CLI bundles")
	}
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	producer := os.Getenv("FAIRYC_CABI_BASELINE_COMPILER")
	if producer == "" {
		producer = compiler
	}
	source := cABICopyExample(t, "c_integer_array_library", "records")
	if producer != compiler {
		useLegacyManifest(t, source)
	} else {
		requireUpgradeSuccess(t, source, producer, "lock")
	}
	if got := observePublicCLI(t, source, producer, "check"); got.status != ExitSuccess || got.stderr != "" {
		t.Fatalf("prepare lock: %+v", got)
	}
	for _, name := range []string{"plain", "named"} {
		t.Run(name, func(t *testing.T) {
			output := "build/" + name + ".zip"
			bundleName := ""
			args := []string{"build-lib", "--locked", "--verify-bundle", "--abi-integer-arrays", "--output", output}
			for _, export := range cABIIntegerArrayExports("records::") {
				args = append(args, "--export", export.Function+"="+export.Symbol)
			}
			if name == "named" {
				bundleName = "packet"
				args = append(args, "--cmake", "--bundle-name", bundleName, "--cxx23")
			}
			requirePublicCLIObservation(t, observePublicCLI(t, source, producer, args...), publicCLIObservation{
				stdout: "built library: " + output + " (" + string(id) + ", lock verified)\n",
			})
			data, err := os.ReadFile(filepath.Join(source, filepath.FromSlash(output)))
			if err != nil {
				t.Fatal(err)
			}
			consumer := t.TempDir()
			const filename = "received bundle.zip"
			received := filepath.Join(consumer, filename)
			if err := os.WriteFile(received, data, 0o600); err != nil {
				t.Fatal(err)
			}
			// Only the absolute Fairy C executable is available in this directory.
			t.Setenv("PATH", "")
			digest := fmt.Sprintf("%x", sha256.Sum256(data))
			want := publicCLIObservation{stdout: fmt.Sprintf("verified library: %s (fairyc.c-static-library-abi/v4, 3 export(s))\nZIP SHA-256: %s\n", id, digest)}
			requirePublicCLIObservation(t, observePublicCLI(t, consumer, compiler, "verify-library", filename), want)
			requirePublicCLIObservation(t, observePublicCLI(t, consumer, compiler, "verify-library", received,
				"--expected-sha256", strings.ToUpper(digest)), want)
			requireVerificationFailure(t, observePublicCLI(t, consumer, compiler, "verify-library", filename,
				"--expected-sha256", strings.Repeat("0", 64)), "SHA-256 does not match")
			entries, err := os.ReadDir(consumer)
			if err != nil || len(entries) != 1 || entries[0].Name() != filename {
				t.Fatalf("verification wrote into the consumer directory: %v, %v", entries, err)
			}
			if after, err := os.ReadFile(received); err != nil || !bytes.Equal(after, data) {
				t.Fatalf("verification changed the input ZIP: %v", err)
			}
			testVerificationMismatches(t, data, bundleName)
		})
	}
}

func requireVerificationFailure(t *testing.T, result publicCLIObservation, want string) {
	t.Helper()
	if result.status != ExitLibraryVerificationFailure || result.stdout != "" || !strings.Contains(result.stderr, want) {
		t.Fatalf("want %q, got %+v", want, result)
	}
}

func testVerificationMismatches(t *testing.T, data []byte, bundleName string) {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var members []cABILibraryMember
	receiptIndex := -1
	for i, file := range reader.File {
		contents, err := fs.ReadFile(reader, file.Name)
		if err != nil {
			t.Fatal(err)
		}
		members = append(members, cABILibraryMember{name: file.Name, data: contents})
		if file.Name == cABIVerificationName(bundleName) {
			receiptIndex = i
		}
	}
	if receiptIndex < 0 {
		t.Fatal("missing test receipt")
	}
	var receipt cABIBundleVerification
	if err := json.Unmarshal(members[receiptIndex].data, &receipt); err != nil {
		t.Fatal(err)
	}
	headerIndex := slices.IndexFunc(members, func(member cABILibraryMember) bool { return member.name == receipt.Header.Path })
	archiveIndex := slices.IndexFunc(members, func(member cABILibraryMember) bool { return member.name == receipt.Archive.Path })
	if headerIndex < 0 || archiveIndex < 0 {
		t.Fatal("missing test header or archive")
	}
	check := func(changed []cABILibraryMember, want string) {
		t.Helper()
		if _, err := verifyCABILibraryZIP(writeVerificationTestZIP(t, changed)); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want %q, got %v", want, err)
		}
	}
	modified := slices.Clone(members)
	modified[headerIndex].data = append(bytes.Clone(modified[headerIndex].data), '\n')
	check(modified, "SHA-256 differs from receipt")
	modified = slices.Clone(members)
	modified[receiptIndex].data = bytes.Replace(modified[receiptIndex].data, []byte(`"schema":`), []byte(`"Schema":"other","schema":`), 1)
	check(modified, "duplicate library JSON field")
	modified = slices.Clone(members)
	updated := receipt
	updated.Symbols = slices.Clone(receipt.Symbols)
	updated.Symbols[0] = "fairy_other"
	modified[receiptIndex].data, err = json.Marshal(updated)
	if err != nil {
		t.Fatal(err)
	}
	check(modified, "differ from the ABI report")
	updated = receipt
	modified[archiveIndex].data = []byte("invalid archive")
	updated.Archive.SHA256 = fmt.Sprintf("%x", sha256.Sum256(modified[archiveIndex].data))
	modified[receiptIndex].data, err = json.Marshal(updated)
	if err != nil {
		t.Fatal(err)
	}
	check(modified, "archive ")
}

func writeVerificationTestZIP(t *testing.T, members []cABILibraryMember) []byte {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for _, member := range members {
		entry, err := writer.Create(member.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(member.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}
