package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/target"
)

const cABISharedCMakeVerificationSchema = "fairyc.c-shared-library-verification/v2"
const cABISharedVerificationSchema = "fairyc.c-shared-library-verification/v1"

type cABISharedVerification struct {
	Schema    string                   `json:"schema"`
	Target    target.ID                `json:"target"`
	ABI       string                   `json:"abi"`
	Symbols   []string                 `json:"symbols"`
	Header    nativeInputDigest        `json:"header"`
	Library   nativeInputDigest        `json:"library"`
	ABIReport nativeInputDigest        `json:"abiReport"`
	CMake     []nativeInputDigest      `json:"cmake,omitempty"`
	Loader    cdriver.CABISharedLoader `json:"loader"`
}

func publishSharedLibrary(native workspaceTargetOptions, sourceRoot, output, lockState string,
	library cbackend.CABILibrary, exports []cbackend.CABIExport, report cABILibraryMember, cmake bool, stdout, stderr io.Writer,
) int {
	id := native.targetID
	assertions, err := cABIInterfaceAssertions(id, library, exports, report.data)
	if err != nil {
		return buildFailure(stderr, err)
	}
	image, loader, err := cdriver.BuildVerifiedCABISharedLibrary(native.profile, library, assertions, native.control)
	if err != nil {
		return buildFailure(stderr, err)
	}
	name := cdriver.CABISharedLibraryName(library.ArchiveStem())
	receipt := cABISharedVerification{
		Schema: cABISharedVerificationSchema, Target: id, ABI: library.ABI, Symbols: library.ExportedSymbols,
		Header:    describeNativeInput(nativeinput.NewFile(library.HeaderName(), []byte(library.Header))),
		Library:   describeNativeInput(nativeinput.NewFile(name, image)),
		ABIReport: describeNativeInput(nativeinput.NewFile(report.name, report.data)),
		Loader:    loader,
	}
	extra := []cABILibraryMember{report}
	if cmake {
		members, err := renderCMakeMembers(id, library, name, false, &loader)
		if err != nil {
			return buildFailure(stderr, err)
		}
		receipt.Schema = cABISharedCMakeVerificationSchema
		for _, member := range members {
			if len(member.data) > cabi.MaxLibraryInterfaceBytes {
				return buildFailure(stderr, fmt.Errorf("shared CMake member %q exceeds size limit", member.name))
			}
			receipt.CMake = append(receipt.CMake, describeNativeInput(nativeinput.NewFile(member.name, member.data)))
		}
		extra = append(extra, members...)
	}
	data, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return buildFailure(stderr, err)
	}
	if len(data) >= cabi.MaxLibraryInterfaceBytes {
		return buildFailure(stderr, fmt.Errorf("shared library receipt exceeds %d bytes", cabi.MaxLibraryInterfaceBytes))
	}
	extra = append(extra,
		cABILibraryMember{name: cABIVerificationName(library.BundleName), data: append(data, '\n')})
	bundle, err := zipCABILibrary(library, name, image, extra...)
	if err != nil {
		return buildFailure(stderr, err)
	}
	if err := publishBuildArtifactWithOptions(sourceRoot, output, bundle, false,
		buildPublicationOptions{Mode: 0o644, Context: native.control.Context}); err != nil {
		return buildFailure(stderr, err)
	}
	if _, err := fmt.Fprintf(stdout, "built shared library: %s (%s, lock %s)\n", output, id, lockState); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func verifyCABISharedLibraryMembers(members map[string]*zip.File, receiptFile *zip.File, bundleName string,
) (cABIBundleVerification, error) {
	var summary cABIBundleVerification
	data, err := readLibraryMember(receiptFile, cabi.MaxLibraryInterfaceBytes)
	if err != nil {
		return summary, err
	}
	var receipt cABISharedVerification
	if err := decodeLibraryObject(data, &receipt); err != nil {
		return summary, fmt.Errorf("shared library verification receipt: %w", err)
	}
	withCMake := receipt.Schema == cABISharedCMakeVerificationSchema
	if withCMake {
		if len(members) != 6 || len(receipt.CMake) != 2 {
			return summary, fmt.Errorf("shared CMake bundle requires two verified CMake members")
		}
	} else if receipt.Schema != cABISharedVerificationSchema || len(members) != 4 || receipt.CMake != nil {
		return summary, fmt.Errorf("expected four verified shared library members and a v1 receipt")
	}
	if receipt.Target != target.X8664LinuxGNU ||
		receipt.ABI != cbackend.CABIStaticLibraryABI || receipt.Loader.Needed == nil {
		return summary, fmt.Errorf("unsupported shared library verification receipt")
	}
	library := cbackend.CABILibrary{BundleName: bundleName}
	name := cdriver.CABISharedLibraryName(library.ArchiveStem())
	if receipt.Library.Path != name || receipt.Loader.SONAME != name ||
		receipt.Header.Path != library.HeaderName() || receipt.ABIReport.Path != cABIInterfaceName(bundleName) {
		return summary, fmt.Errorf("shared verification receipt member names differ from the bundle")
	}
	summary = cABIBundleVerification{
		Schema: receipt.Schema, Target: receipt.Target, ABI: receipt.ABI, Symbols: receipt.Symbols,
		Header: receipt.Header, Archive: receipt.Library, ABIReport: receipt.ABIReport,
	}
	report, err := verifyLibraryInterfaceMembers(members, summary)
	if err != nil {
		return summary, err
	}
	image, err := readVerifiedLibraryMember(members, receipt.Library, cdriver.MaxNativeArtifactBytes)
	if err != nil {
		return summary, err
	}
	loader, err := cdriver.VerifyCABISharedLibrary(image, name, receipt.Symbols)
	if err != nil {
		return summary, err
	}
	if !slices.Equal(loader.Needed, receipt.Loader.Needed) {
		return summary, fmt.Errorf("shared verification receipt dependencies differ from ELF metadata")
	}
	if withCMake {
		// Reconstruct from the checked interface and ELF. A digest alone would
		// allow a rewritten receipt to bless arbitrary CMake commands.
		library.ABI, library.ExportedSymbols = report.ABI, summary.Symbols
		library.HasRecordExports = len(report.Records) != 0
		expected, err := renderCMakeMembers(receipt.Target, library, name, false, &loader)
		if err != nil {
			return summary, err
		}
		for i, member := range expected {
			digest := receipt.CMake[i]
			if digest.Path != member.name {
				return summary, fmt.Errorf("unexpected shared CMake member %q", digest.Path)
			}
			data, err := readVerifiedLibraryMember(members, digest, cabi.MaxLibraryInterfaceBytes)
			if err != nil {
				return summary, err
			}
			if !bytes.Equal(data, member.data) {
				return summary, fmt.Errorf("shared CMake member %q differs from the verified interface and ELF", member.name)
			}
		}
	}
	return summary, nil
}
