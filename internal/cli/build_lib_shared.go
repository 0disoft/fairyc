package cli

import (
	"archive/zip"
	"context"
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

const cABISharedVerificationSchema = "fairyc.c-shared-library-verification/v1"

type cABISharedVerification struct {
	Schema    string                   `json:"schema"`
	Target    target.ID                `json:"target"`
	ABI       string                   `json:"abi"`
	Symbols   []string                 `json:"symbols"`
	Header    nativeInputDigest        `json:"header"`
	Library   nativeInputDigest        `json:"library"`
	ABIReport nativeInputDigest        `json:"abiReport"`
	Loader    cdriver.CABISharedLoader `json:"loader"`
}

func publishSharedLibrary(ctx context.Context, sourceRoot, output, lockState string, profile cdriver.Profile,
	library cbackend.CABILibrary, exports []cbackend.CABIExport, report cABILibraryMember, stdout, stderr io.Writer,
) int {
	id := target.X8664LinuxGNU
	assertions, err := cABIInterfaceAssertions(id, library, exports, report.data)
	if err != nil {
		return buildFailure(stderr, err)
	}
	image, loader, err := cdriver.BuildVerifiedCABISharedLibrary(profile, library, assertions, cdriver.NativeBuildControl{Context: ctx})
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
	data, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return buildFailure(stderr, err)
	}
	if len(data) >= cabi.MaxLibraryInterfaceBytes {
		return buildFailure(stderr, fmt.Errorf("shared library receipt exceeds %d bytes", cabi.MaxLibraryInterfaceBytes))
	}
	bundle, err := zipCABILibrary(library, name, image, report,
		cABILibraryMember{name: cABIVerificationName(library.BundleName), data: append(data, '\n')})
	if err != nil {
		return buildFailure(stderr, err)
	}
	if err := publishBuildArtifactWithOptions(sourceRoot, output, bundle, false,
		buildPublicationOptions{Mode: 0o644, Context: ctx}); err != nil {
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
	if len(members) != 4 {
		return summary, fmt.Errorf("expected four verified shared library members")
	}
	data, err := readLibraryMember(receiptFile, cabi.MaxLibraryInterfaceBytes)
	if err != nil {
		return summary, err
	}
	var receipt cABISharedVerification
	if err := decodeLibraryObject(data, &receipt); err != nil {
		return summary, fmt.Errorf("shared library verification receipt: %w", err)
	}
	if receipt.Schema != cABISharedVerificationSchema || receipt.Target != target.X8664LinuxGNU ||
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
	if _, err := verifyLibraryInterfaceMembers(members, summary); err != nil {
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
	return summary, nil
}
