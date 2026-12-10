package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/target"
)

// Use the serialized interface, since those are the bytes a consumer receives.
// The native compiler checks these assertions before seeing the Fairy wrappers.
func cABIInterfaceAssertions(id target.ID, library cbackend.CABILibrary, exports []cbackend.CABIExport, data []byte) (string, error) {
	report, err := cabi.ReadLibraryInterface(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	if report.Target != id || report.ABI != library.ABI {
		return "", fmt.Errorf("C library interface target or ABI differs from the selected bundle")
	}
	requested := make([]string, 0, len(exports))
	for _, export := range exports {
		requested = append(requested, export.Symbol)
	}
	slices.Sort(requested)
	if !slices.Equal(requested, library.ExportedSymbols) || len(report.Functions) != len(requested) {
		return "", fmt.Errorf("C library interface symbols differ from requested exports")
	}
	var assertions strings.Builder
	for index, function := range report.Functions {
		if function.Symbol != requested[index] {
			return "", fmt.Errorf("C library interface symbol %q differs from requested export %q", function.Symbol, requested[index])
		}
		parameters := make([]string, 0, max(1, len(function.Parameters)))
		for _, parameter := range function.Parameters {
			parameters = append(parameters, parameter.C)
		}
		if len(parameters) == 0 {
			parameters = append(parameters, "void")
		}
		fmt.Fprintf(&assertions, "_Static_assert(_Generic(&%s, %s (*)(%s): 1, default: 0), \"ABI function %s\");\n",
			function.Symbol, function.Result.C, strings.Join(parameters, ", "), function.Symbol)
	}
	for _, record := range report.Records {
		typ := "struct " + record.Tag
		fmt.Fprintf(&assertions, "_Static_assert(sizeof(%s) == UINT64_C(%d), \"ABI record %s size\");\n", typ, record.SizeBytes, record.Tag)
		fmt.Fprintf(&assertions, "_Static_assert(_Alignof(%s) == UINT64_C(%d), \"ABI record %s alignment\");\n", typ, record.AlignmentBytes, record.Tag)
		for _, field := range record.Fields {
			pointer := field.Type.C + " *"
			if field.Type.ArrayLength != 0 {
				pointer = fmt.Sprintf("%s (*)[UINT64_C(%d)]", field.Type.C, field.Type.ArrayLength)
			}
			fmt.Fprintf(&assertions, "_Static_assert(offsetof(%s, %s) == UINT64_C(%d), \"ABI field %s.%s offset\");\n",
				typ, field.Name, field.OffsetBytes, record.Tag, field.Name)
			fmt.Fprintf(&assertions, "_Static_assert(_Generic(&((%s *)0)->%s, %s: 1, default: 0), \"ABI field %s.%s type\");\n",
				typ, field.Name, pointer, record.Tag, field.Name)
		}
	}
	return assertions.String(), nil
}

const (
	cABIBundleVerificationSchema = "fairyc.c-library-verification/v1"
	cABIVerificationSuffix       = "_verification.json"
)

type cABIBundleVerification struct {
	Schema    string            `json:"schema"`
	Target    target.ID         `json:"target"`
	ABI       string            `json:"abi"`
	Symbols   []string          `json:"symbols"`
	Header    nativeInputDigest `json:"header"`
	Archive   nativeInputDigest `json:"archive"`
	ABIReport nativeInputDigest `json:"abiReport"`
}

func cABIVerificationMember(id target.ID, library cbackend.CABILibrary, archiveName string, archive []byte, report cABILibraryMember) (cABILibraryMember, error) {
	receipt := cABIBundleVerification{
		Schema: cABIBundleVerificationSchema, Target: id, ABI: library.ABI, Symbols: library.ExportedSymbols,
		Header:    describeNativeInput(nativeinput.NewFile(library.HeaderName(), []byte(library.Header))),
		Archive:   describeNativeInput(nativeinput.NewFile(archiveName, archive)),
		ABIReport: describeNativeInput(nativeinput.NewFile(report.name, report.data)),
	}
	data, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return cABILibraryMember{}, err
	}
	return cABILibraryMember{cABIVerificationName(library.BundleName), append(data, '\n')}, nil
}

func cABIVerificationName(bundleName string) string {
	return cABIBundleStem(bundleName) + cABIVerificationSuffix
}
