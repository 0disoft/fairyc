package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/hir"
)

var cABIExportPath = regexp.MustCompile(`^(?:[a-zA-Z_][a-zA-Z0-9_]*::)+[a-zA-Z_][a-zA-Z0-9_]*$`)

func runBuildLib(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	var options stableNativeOptions
	var abi cbackend.CABILibraryOptions
	var cmake bool
	var output string
	var exports []cbackend.CABIExport
	_, err := parseCommandFlags(arguments, flagSchema{
		Command: "build-lib",
		Flags: []flagDefinition{
			{Name: "--output", Kind: flagScalar}, {Name: "--export", Kind: flagSlice},
			{Name: "--locked"}, {Name: "--release"}, {Name: "--abi-records"}, {Name: "--cmake"},
			{Name: "--abi-nested-records"}, {Name: "--abi-byte-arrays"}, {Name: "--bundle-name", Kind: flagScalar},
			{Name: "--abi-report"},
		},
		Required: []string{"--output", "--export"},
	}, func(flag, value string) error {
		switch flag {
		case "--output":
			if _, err := validateBuildOutput(value); err != nil || path.Ext(value) != ".zip" {
				return fmt.Errorf("build-lib output must be a portable .zip path under build/")
			}
			output = value
		case "--export":
			name, symbol, found := strings.Cut(value, "=")
			if !found || !cABIExportPath.MatchString(name) || symbol == "" {
				return fmt.Errorf("build-lib --export requires module::function=C_symbol")
			}
			exports = append(exports, cbackend.CABIExport{Function: name, Symbol: symbol})
		case "--locked":
			options.locked = true
		case "--release":
			options.release = true
		case "--abi-records":
			abi.Records = true
		case "--abi-nested-records":
			abi.NestedRecords = true
		case "--abi-byte-arrays":
			abi.ByteArrays = true
		case "--abi-report":
			abi.Report = true
		case "--cmake":
			cmake = true
		case "--bundle-name":
			if !cbackend.ValidCABIBundleName(value) {
				return fmt.Errorf("build-lib --bundle-name requires 1–32 lowercase ASCII letters or digits, starting with a letter")
			}
			abi.BundleName = value
		}
		return nil
	})
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	if abi.BundleName != "" && !cmake {
		return invocationError(stderr, "build-lib --bundle-name requires --cmake")
	}
	native, err := stableNativeTargetOptions(options)
	if err != nil {
		return buildFailure(stderr, err)
	}
	workspace, lockState, err := loadWorkspaceWithLock(sourceRoot, options.locked)
	if err != nil {
		if code, handled := stableWorkspaceLoadFailure(stderr, err); handled {
			return code
		}
		return packageFailure(stderr, err)
	}
	subset := "C static library ABI " + abi.Version()
	program, code := checkWorkspaceMIR(workspace, workspaceCompilePolicy{stableDiagnostics: true}, subset, stderr)
	if code != ExitSuccess {
		return code
	}
	rootID, err := workspace.RootPackageID()
	if err != nil {
		return buildFailure(stderr, err)
	}
	for i := range exports {
		exports[i].Function = hir.QualifiedModulePath(rootID, exports[i].Function)
	}
	emissionProfile, _ := workspaceEmissionProfile(native.targetID)
	library, err := cbackend.EmitCABILibraryWithOptions(program, exports, emissionProfile, abi)
	if err != nil {
		return buildFailure(stderr, err)
	}
	name, archive, err := cdriver.BuildCABIArchive(native.targetID, native.compilerName, native.profile, library)
	if err != nil {
		return buildFailure(stderr, err)
	}
	var extra []cABILibraryMember
	if cmake {
		extra, err = cABICMakeMembers(native.targetID, library, name)
		if err != nil {
			return buildFailure(stderr, err)
		}
	}
	if library.Interface != nil {
		data, err := json.MarshalIndent(library.Interface, "", "  ")
		if err != nil {
			return buildFailure(stderr, err)
		}
		if len(data) >= cabi.MaxLibraryInterfaceBytes {
			return buildFailure(stderr, fmt.Errorf("C library interface exceeds %d bytes", cabi.MaxLibraryInterfaceBytes))
		}
		reportName := "fairyc_abi.json"
		if library.BundleName != "" {
			reportName = "fairyc_" + library.BundleName + "_abi.json"
		}
		extra = append(extra, cABILibraryMember{reportName, append(data, '\n')})
	}
	bundle, err := zipCABILibrary(library, name, archive, extra...)
	if err != nil {
		return buildFailure(stderr, err)
	}
	if err := publishBuildArtifactWithOptions(sourceRoot, output, bundle, false, buildPublicationOptions{Mode: 0o644}); err != nil {
		return buildFailure(stderr, err)
	}
	if _, err := fmt.Fprintf(stdout, "built library: %s (%s, lock %s)\n", output, native.targetID, lockState); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

type cABILibraryMember struct {
	name string
	data []byte
}

func zipCABILibrary(library cbackend.CABILibrary, archiveName string, archive []byte, extra ...cABILibraryMember) ([]byte, error) {
	var buffer bytes.Buffer
	bundle := zip.NewWriter(&buffer)
	members := []cABILibraryMember{{library.HeaderName(), []byte(library.Header)}, {archiveName, archive}}
	for _, member := range append(members, extra...) {
		entry := zip.FileHeader{Name: member.name, Method: zip.Deflate}
		entry.SetMode(0o644)
		writer, err := bundle.CreateHeader(&entry)
		if err != nil {
			return nil, err
		}
		if _, err := writer.Write(member.data); err != nil {
			return nil, err
		}
	}
	if err := bundle.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
