package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/durablefile"
)

const (
	maxCABILibraryZIPBytes         = 128 << 20
	maxCABILibraryHeaderBytes      = 32 << 20
	ExitLibraryVerificationFailure = 1
)

func runVerifyLibrary(args []string, sourceRoot string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return invocationError(stderr, "verify-library requires a bundle ZIP")
	}
	var expected string
	_, err := parseCommandFlags(args[1:], flagSchema{
		Command: "verify-library", Flags: []flagDefinition{{Name: "--expected-sha256", Kind: flagScalar}},
	}, func(_ string, value string) error {
		if !validSHA256Hex(value) {
			return fmt.Errorf("verify-library --expected-sha256 requires 64 hexadecimal digits")
		}
		expected = strings.ToLower(value)
		return nil
	})
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	bundle, err := readLibraryZIP(sourceRoot, args[0])
	var receipt cABIBundleVerification
	var digest string
	if err == nil {
		digest = fmt.Sprintf("%x", sha256.Sum256(bundle))
		if expected != "" && digest != expected {
			err = fmt.Errorf("bundle ZIP SHA-256 does not match --expected-sha256")
		} else {
			receipt, err = verifyCABILibraryZIP(bundle)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "verify-library %q: %s\n", args[0], safeDisplayText(err.Error()))
		return ExitLibraryVerificationFailure
	}
	if _, err := fmt.Fprintf(stdout, "verified library: %s (%s, %d export(s))\nZIP SHA-256: %s\n",
		receipt.Target, receipt.ABI, len(receipt.Symbols), digest); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func validSHA256Hex(value string) bool {
	if len(value) != sha256.Size*2 {
		return false
	}
	var decoded [sha256.Size]byte
	_, err := hex.Decode(decoded[:], []byte(value))
	return err == nil
}

func readLibraryZIP(sourceRoot, name string) ([]byte, error) {
	if !filepath.IsAbs(name) {
		name = filepath.Join(sourceRoot, name)
	}
	root, err := os.OpenRoot(filepath.Dir(name))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := durablefile.OpenRegular(root, filepath.Base(name))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() <= 0 || info.Size() > maxCABILibraryZIPBytes {
		return nil, fmt.Errorf("bundle ZIP size must be 1..%d bytes", maxCABILibraryZIPBytes)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxCABILibraryZIPBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != info.Size() {
		return nil, fmt.Errorf("bundle ZIP size changed during read")
	}
	return data, nil
}

func verifyCABILibraryZIP(data []byte) (cABIBundleVerification, error) {
	if err := checkLibraryZIPDirectory(data); err != nil {
		return cABIBundleVerification{}, err
	}
	bundle, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return cABIBundleVerification{}, err
	}
	if len(bundle.File) != 4 && len(bundle.File) != 6 {
		return cABIBundleVerification{}, fmt.Errorf("expected four verified library members or six with CMake metadata")
	}
	members := make(map[string]*zip.File, len(bundle.File))
	var receiptFile *zip.File
	var bundleName string
	for _, file := range bundle.File {
		if file.Name == "" || strings.ContainsAny(file.Name, "/\\\x00") || !file.Mode().IsRegular() {
			return cABIBundleVerification{}, fmt.Errorf("invalid bundle member %q", file.Name)
		}
		if members[file.Name] != nil {
			return cABIBundleVerification{}, fmt.Errorf("duplicate bundle member %q", file.Name)
		}
		members[file.Name] = file
		if file.Name == cABIVerificationName("") {
			if receiptFile != nil {
				return cABIBundleVerification{}, fmt.Errorf("multiple bundle verification receipts")
			}
			receiptFile = file
			continue
		}
		if stem, matched := strings.CutSuffix(file.Name, cABIVerificationSuffix); matched {
			name, named := strings.CutPrefix(stem, cABIBundleBase+"_")
			if !named || !cbackend.ValidCABIBundleName(name) || receiptFile != nil {
				return cABIBundleVerification{}, fmt.Errorf("invalid or multiple bundle verification receipts")
			}
			receiptFile, bundleName = file, name
		}
	}
	if receiptFile == nil {
		return cABIBundleVerification{}, fmt.Errorf("bundle requires a build-lib --verify-bundle receipt")
	}
	library := cbackend.CABILibrary{BundleName: bundleName}
	if members[cdriver.CABISharedLibraryName(library.ArchiveStem())] != nil {
		return verifyCABISharedLibraryMembers(members, receiptFile, bundleName)
	}
	receipt, err := verifyCABILibraryMembers(members, receiptFile, bundleName)
	if err != nil {
		return cABIBundleVerification{}, err
	}
	return receipt, nil
}

// The producer emits a small single-disk directory. Bound the region the ZIP
// parser can allocate directory entries from before passing it the full file.
func checkLibraryZIPDirectory(data []byte) error {
	const endRecordBytes, zipEndSearchBytes = 22, 65 * 1024
	order := binary.LittleEndian
	// Check the same final end signature archive/zip will consider.
	for end := len(data) - endRecordBytes; end >= max(0, len(data)-zipEndSearchBytes); end-- {
		record := data[end:]
		if order.Uint32(record) != 0x06054b50 {
			continue
		}
		if int(order.Uint16(record[20:])) != len(record)-endRecordBytes {
			return fmt.Errorf("invalid verified library ZIP end record")
		}
		count := order.Uint16(record[10:])
		if count != 4 && count != 6 {
			return fmt.Errorf("expected four verified library members or six with CMake metadata")
		}
		size, start := uint64(order.Uint32(record[12:])), uint64(order.Uint32(record[16:]))
		if order.Uint32(record[4:]) != 0 || order.Uint16(record[8:]) != count || size > 64<<10 || start+size != uint64(end) {
			return fmt.Errorf("invalid verified library ZIP directory")
		}
		return checkLibraryZIPDirectoryEntries(data[start:end], int(count))
	}
	return fmt.Errorf("missing verified library ZIP directory")
}

func checkLibraryZIPDirectoryEntries(directory []byte, count int) error {
	const directoryHeaderBytes = 46
	order := binary.LittleEndian
	for range count {
		if len(directory) < directoryHeaderBytes || order.Uint32(directory) != 0x02014b50 {
			return fmt.Errorf("invalid verified library ZIP directory entry")
		}
		size := directoryHeaderBytes + int(order.Uint16(directory[28:])) +
			int(order.Uint16(directory[30:])) + int(order.Uint16(directory[32:]))
		if size > len(directory) {
			return fmt.Errorf("invalid verified library ZIP directory entry size")
		}
		directory = directory[size:]
	}
	if len(directory) != 0 {
		return fmt.Errorf("verified library ZIP directory entry count does not match")
	}
	return nil
}

func verifyCABILibraryMembers(members map[string]*zip.File, receiptFile *zip.File, bundleName string) (cABIBundleVerification, error) {
	var receipt cABIBundleVerification
	data, err := readLibraryMember(receiptFile, cabi.MaxLibraryInterfaceBytes)
	if err != nil {
		return receipt, err
	}
	if err := decodeLibraryObject(data, &receipt); err != nil {
		return receipt, fmt.Errorf("verification receipt: %w", err)
	}
	if receipt.Schema != cABIBundleVerificationSchema {
		return receipt, fmt.Errorf("unsupported C library verification receipt schema")
	}
	library := cbackend.CABILibrary{BundleName: bundleName}
	archiveName, supported := cdriver.CABIArchiveName(receipt.Target, library.ArchiveStem())
	if !supported {
		return receipt, fmt.Errorf("unsupported C library verification target %q", receipt.Target)
	}
	if receipt.Header.Path != library.HeaderName() || receipt.Archive.Path != archiveName || receipt.ABIReport.Path != cABIInterfaceName(bundleName) {
		return receipt, fmt.Errorf("verification receipt member names do not match the bundle and target")
	}
	report, err := verifyLibraryInterfaceMembers(members, receipt)
	if err != nil {
		return receipt, err
	}
	if len(members) == 6 || bundleName != "" {
		if err := verifyLibraryCMakeMembers(members, bundleName, receipt, len(report.Records) != 0); err != nil {
			return receipt, err
		}
	}
	archive, err := readVerifiedLibraryMember(members, receipt.Archive, cdriver.MaxCABILibraryArchiveBytes)
	if err != nil {
		return receipt, err
	}
	if err := cdriver.VerifyCABILibraryArchive(receipt.Target, archive, receipt.Symbols); err != nil {
		return receipt, fmt.Errorf("archive %q: %w", archiveName, err)
	}
	return receipt, nil
}

func verifyLibraryInterfaceMembers(members map[string]*zip.File, receipt cABIBundleVerification) (cabi.LibraryInterface, error) {
	if _, err := readVerifiedLibraryMember(members, receipt.Header, maxCABILibraryHeaderBytes); err != nil {
		return cabi.LibraryInterface{}, err
	}
	reportBytes, err := readVerifiedLibraryMember(members, receipt.ABIReport, cabi.MaxLibraryInterfaceBytes)
	if err != nil {
		return cabi.LibraryInterface{}, err
	}
	if err := validateLibraryJSON(reportBytes); err != nil {
		return cabi.LibraryInterface{}, fmt.Errorf("ABI report: %w", err)
	}
	report, err := cabi.ReadLibraryInterface(bytes.NewReader(reportBytes))
	if err != nil {
		return cabi.LibraryInterface{}, err
	}
	symbols := make([]string, len(report.Functions))
	for index, function := range report.Functions {
		symbols[index] = function.Symbol
	}
	slices.Sort(symbols)
	if report.Target != receipt.Target || report.ABI != receipt.ABI || !slices.Equal(receipt.Symbols, symbols) {
		return cabi.LibraryInterface{}, fmt.Errorf("verification receipt target, ABI or symbols differ from the ABI report")
	}
	return report, nil
}

func verifyLibraryCMakeMembers(members map[string]*zip.File, name string, receipt cABIBundleVerification, records bool) error {
	pkg, metadataName := cABICMakeNames(name)
	configName := pkg + "Config.cmake"
	if members[configName] == nil || members[metadataName] == nil {
		return fmt.Errorf("bundle requires CMake members %q and %q", configName, metadataName)
	}
	if _, err := readLibraryMember(members[configName], cabi.MaxLibraryInterfaceBytes); err != nil {
		return err
	}
	data, err := readLibraryMember(members[metadataName], cabi.MaxLibraryInterfaceBytes)
	if err != nil {
		return err
	}
	var metadata cABICMakeMetadata
	if err := decodeLibraryObject(data, &metadata); err != nil {
		return fmt.Errorf("CMake metadata: %w", err)
	}
	if metadata.Schema != cABICMakeSchema || metadata.Target != receipt.Target || metadata.ABI != receipt.ABI ||
		metadata.Header != receipt.Header.Path || metadata.Archive != receipt.Archive.Path ||
		!slices.Equal(metadata.Symbols, receipt.Symbols) || metadata.Records != records {
		return fmt.Errorf("CMake metadata differs from the verified library interface")
	}
	return nil
}

func readVerifiedLibraryMember(members map[string]*zip.File, expected nativeInputDigest, limit int) ([]byte, error) {
	if file := members[expected.Path]; file != nil {
		data, err := readLibraryMember(file, limit)
		if err != nil {
			return nil, err
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != expected.SHA256 {
			return nil, fmt.Errorf("bundle member %q SHA-256 differs from receipt", expected.Path)
		}
		return data, nil
	}
	return nil, fmt.Errorf("bundle is missing member %q", expected.Path)
}

func readLibraryMember(file *zip.File, limit int) ([]byte, error) {
	if file.UncompressedSize64 == 0 || file.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("invalid bundle member size for %q", file.Name)
	}
	reader, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("open bundle member %q: %w", file.Name, err)
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, int64(file.UncompressedSize64)+1))
	if err != nil {
		return nil, fmt.Errorf("read bundle member %q: %w", file.Name, err)
	}
	if uint64(len(data)) != file.UncompressedSize64 {
		return nil, fmt.Errorf("unexpected bundle member size for %q", file.Name)
	}
	return data, nil
}

func decodeLibraryObject(data []byte, value any) error {
	if err := validateLibraryJSON(data); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(value)
}

// The v1 receipt and report contain only shallow objects and arrays. Reject
// duplicate fields, including case aliases accepted by encoding/json structs.
func validateLibraryJSON(data []byte) error {
	if !utf8.Valid(data) {
		return fmt.Errorf("invalid JSON encoding")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := readLibraryJSONValue(decoder, 0); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("unexpected data after library JSON")
	}
	return nil
}

func readLibraryJSONValue(decoder *json.Decoder, depth int) error {
	if depth > 12 {
		return fmt.Errorf("library JSON exceeds nesting limit")
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	switch token {
	case json.Delim('{'):
		seen := map[string]bool{}
		for decoder.More() {
			name, err := decoder.Token()
			if err != nil {
				return err
			}
			field, ok := name.(string)
			if !ok {
				return fmt.Errorf("invalid library JSON field")
			}
			key := strings.ToUpper(field)
			if seen[key] {
				return fmt.Errorf("duplicate library JSON field")
			}
			seen[key] = true
			if err := readLibraryJSONValue(decoder, depth+1); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for decoder.More() {
			if err := readLibraryJSONValue(decoder, depth+1); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	_, err = decoder.Token()
	return err
}
