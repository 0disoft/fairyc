package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/target"
)

var cABIExportPath = regexp.MustCompile(`^(?:[a-zA-Z_][a-zA-Z0-9_]*::)+[a-zA-Z_][a-zA-Z0-9_]*$`)

func runBuildLibrary(ctx context.Context, arguments []string, sourceRoot string, stdout, stderr io.Writer, preview bool) int {
	if !preview && slices.Contains(arguments, "--host-library") {
		return buildHostLibrary(ctx, arguments, sourceRoot, stdout, stderr)
	}
	if preview && slices.Contains(arguments, "--diagnostics-json") {
		var report browserDiagnostic
		var messages bytes.Buffer
		code := buildLibraryCommand(ctx, arguments, sourceRoot, stdout, &messages, preview, &report)
		return report.write(stderr, code, messages.String())
	}
	return buildLibraryCommand(ctx, arguments, sourceRoot, stdout, stderr, preview, nil)
}

func buildLibraryCommand(ctx context.Context, arguments []string, sourceRoot string, stdout, stderr io.Writer, preview bool, diag *browserDiagnostic) int {
	var options stableNativeOptions
	var previewTarget target.ID
	var previewCompiler string
	var abi cbackend.CABILibraryOptions
	var cmake, verifyBundle, shared bool
	var output string
	var exports []cbackend.CABIExport
	schema := flagSchema{
		Command: "build-lib",
		Flags: []flagDefinition{
			{Name: "--output", Kind: flagScalar}, {Name: "--export", Kind: flagSlice},
			{Name: "--locked"}, {Name: "--release"}, {Name: "--abi-records"}, {Name: "--cmake"},
			{Name: "--abi-nested-records"}, {Name: "--abi-byte-arrays"}, {Name: "--abi-integer-arrays"},
			{Name: "--bundle-name", Kind: flagScalar},
			{Name: "--abi-report"}, {Name: "--verify-bundle"},
			{Name: "--cxx23"},
		},
		Required: []string{"--output", "--export"},
	}
	if preview {
		schema.Experimental = true
		schema.Flags = append(schema.Flags, flagDefinition{Name: "--plan"}, flagDefinition{Name: "--diagnostics-json"}, flagDefinition{Name: "--frame-contract"}, flagDefinition{Name: "--bindings"}, flagDefinition{Name: "--cache"})
		for _, profile := range cbackend.BrowserProfiles() {
			if profile.Flag != "" {
				schema.Flags = append(schema.Flags, flagDefinition{Name: profile.Flag})
			}
		}
		if slices.Contains(arguments, "--plan") {
			schema.Required = []string{"--export"}
		}
		schema.Flags = append(schema.Flags, flagDefinition{Name: "--target", Kind: flagScalar}, flagDefinition{Name: "--cc", Kind: flagScalar})
		schema.Required = append(schema.Required, "--target", "--cc")
	} else {
		schema.Flags = append(schema.Flags, flagDefinition{Name: "--shared"})
	}
	seen, err := parseCommandFlags(arguments, schema, func(flag, value string) error {
		switch flag {
		case "--target":
			previewTarget = target.ID(value)
			if previewTarget != target.AArch64LinuxGNU && previewTarget != target.AArch64AppleDarwin && previewTarget != target.Wasm32Emscripten {
				return fmt.Errorf("experimental build-lib requires --target aarch64-linux-gnu or aarch64-apple-darwin or wasm32-unknown-emscripten")
			}
		case "--cc":
			previewCompiler = value
		case "--output":
			if _, err := validateBuildOutput(value); err != nil || path.Ext(value) != ".zip" {
				return fmt.Errorf("build-lib output must be a portable .zip path under build/")
			}
			output = value
		case "--export":
			name, symbol, found := strings.Cut(value, "=")
			if !found || !cABIExportPath.MatchString(name) || symbol == "" {
				if diag != nil {
					diag.set("EXPORT_FORMAT", value, "module::function=C_symbol", "Supply a qualified function and a nonempty export name.")
				}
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
		case "--abi-integer-arrays":
			abi.IntegerArrays = true
		case "--abi-report":
			abi.Report = true
		case "--verify-bundle":
			verifyBundle, abi.Report = true, true
		case "--cxx23":
			abi.CXX23 = true
		case "--cmake":
			cmake = true
		case "--shared":
			shared = true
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
	if preview {
		if diag != nil && previewTarget != target.Wasm32Emscripten {
			return invocationError(stderr, "--diagnostics-json requires wasm32-unknown-emscripten")
		}
		var selected cbackend.BrowserProfile
		for _, profile := range cbackend.BrowserProfiles() {
			if !seen[profile.Flag] {
				continue
			}
			if previewTarget != target.Wasm32Emscripten {
				return invocationError(stderr, profile.Flag+" requires wasm32-unknown-emscripten")
			}
			if selected.Flag != "" {
				if diag != nil {
					diag.set("PROFILE_CONFLICT", selected.Flag+" "+profile.Flag, "one browser profile", "Keep only one browser profile flag.")
				}
				return invocationError(stderr, "wasm32 build-lib cannot combine "+selected.Flag+" and "+profile.Flag)
			}
			selected = profile
		}
		if seen["--frame-contract"] && (!seen["--plan"] || !(selected.Options.BrowserFrames || selected.Options.BrowserFramesV2)) {
			return invocationError(stderr, "--frame-contract requires --plan and either --frame-buffer or --frame-buffer-v2")
		}
		if seen["--cache"] && (previewTarget != target.Wasm32Emscripten || seen["--plan"]) {
			return invocationError(stderr, "--cache requires a wasm32 build without --plan")
		}
		if previewTarget == target.Wasm32Emscripten {
			if previewCompiler != "emcc" || abi != (cbackend.CABILibraryOptions{}) || cmake {
				return invocationError(stderr, "wasm32 build-lib requires --cc emcc and scalar exports without native bundle options")
			}
			return buildBrowserLibrary(ctx, sourceRoot, output, exports, options, selected.Options, seen, diag, stdout, stderr)
		}
		if seen["--bindings"] {
			return invocationError(stderr, "--bindings requires wasm32-unknown-emscripten")
		}
		if seen["--plan"] {
			return invocationError(stderr, "--plan requires wasm32-unknown-emscripten")
		}
		native, _ := cdriver.LookupNativeTarget(previewTarget)
		if previewCompiler != native.Compilers[0] {
			if previewTarget == target.AArch64LinuxGNU {
				return invocationError(stderr, "ARM64 preview requires --cc gcc")
			}
			return invocationError(stderr, "Apple Silicon preview requires --cc clang")
		}
		if previewTarget == target.AArch64AppleDarwin && (cmake || abi.CXX23) {
			return invocationError(stderr, "Apple Silicon preview supports a C11 static bundle without CMake")
		}
	}
	if abi.BundleName != "" && !cmake && !shared {
		return invocationError(stderr, "build-lib --bundle-name requires --cmake")
	}
	if shared {
		if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
			return invocationError(stderr, "build-lib --shared requires Linux AMD64")
		}
		if abi.CXX23 || abi.NestedRecords || abi.ByteArrays || abi.IntegerArrays {
			return invocationError(stderr, "build-lib --shared supports C11 ABI v1 only")
		}
		abi.Report = true
	}
	if runtime.GOOS == "linux" {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt)
		defer stop()
	}
	var native workspaceTargetOptions
	if preview {
		if abi.NestedRecords || abi.ByteArrays || abi.IntegerArrays {
			return invocationError(stderr, "ARM64 preview library supports C11 integers and flat integer records")
		}
		native = options.forNativeTarget(ctx, previewTarget, previewCompiler)
		verifyBundle, abi.Report = true, true
	} else {
		native, err = stableNativeTargetOptions(ctx, options)
		if err != nil {
			return buildFailure(stderr, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return buildFailure(stderr, err)
	}
	workspace, lockState, err := loadWorkspaceWithLock(sourceRoot, native.locked)
	if err != nil {
		if code, handled := stableWorkspaceLoadFailure(stderr, err); handled {
			return code
		}
		return packageFailure(stderr, err)
	}
	subset := "C static library ABI " + abi.Version()
	if shared {
		subset = "C shared library ABI " + abi.Version()
	}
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
	report, err := cABIInterfaceMember(library)
	if err != nil {
		return buildFailure(stderr, err)
	}
	if shared {
		return publishSharedLibrary(native, sourceRoot, output, lockState, library, exports, report, cmake, stdout, stderr)
	}
	var assertions string
	if verifyBundle {
		assertions, err = cABIInterfaceAssertions(native.targetID, library, exports, report.data)
		if err != nil {
			return buildFailure(stderr, err)
		}
		if assertions == "" {
			return buildFailure(stderr, fmt.Errorf("verified C library requires interface assertions"))
		}
	}
	name, archive, err := native.control.BuildCABIArchive(native.targetID, native.compilerName, native.profile, library, assertions)
	if err != nil {
		return buildFailure(stderr, err)
	}
	var extra []cABILibraryMember
	if cmake {
		extra, err = cABICMakeMembers(native.targetID, library, name, abi.CXX23)
		if err != nil {
			return buildFailure(stderr, err)
		}
	}
	if report.name != "" {
		extra = append(extra, report)
	}
	if verifyBundle {
		evidence, err := cABIVerificationMember(native.targetID, library, name, archive, report)
		if err != nil {
			return buildFailure(stderr, err)
		}
		extra = append(extra, evidence)
	}
	bundle, err := zipCABILibrary(library, name, archive, extra...)
	if err != nil {
		return buildFailure(stderr, err)
	}
	if err := publishBuildArtifactWithOptions(sourceRoot, output, bundle, false, buildPublicationOptions{Mode: 0o644, Context: ctx}); err != nil {
		return buildFailure(stderr, err)
	}
	if _, err := fmt.Fprintf(stdout, "built library: %s (%s, lock %s)\n", output, native.targetID, lockState); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func cABIInterfaceMember(library cbackend.CABILibrary) (cABILibraryMember, error) {
	if library.Interface == nil {
		return cABILibraryMember{}, nil
	}
	data, err := json.MarshalIndent(library.Interface, "", "  ")
	if err != nil {
		return cABILibraryMember{}, err
	}
	if len(data) >= cabi.MaxLibraryInterfaceBytes {
		return cABILibraryMember{}, fmt.Errorf("C library interface exceeds %d bytes", cabi.MaxLibraryInterfaceBytes)
	}
	return cABILibraryMember{cABIInterfaceName(library.BundleName), append(data, '\n')}, nil
}

func cABIInterfaceName(bundleName string) string {
	return cABIBundleStem(bundleName) + "_abi.json"
}

const cABIBundleBase = "fairyc"

func cABIBundleStem(bundleName string) string {
	if bundleName == "" {
		return cABIBundleBase
	}
	return cABIBundleBase + "_" + bundleName
}

type cABILibraryMember struct {
	name string
	data []byte
}

func zipCABILibrary(library cbackend.CABILibrary, archiveName string, archive []byte, extra ...cABILibraryMember) ([]byte, error) {
	members := []cABILibraryMember{{library.HeaderName(), []byte(library.Header)}, {archiveName, archive}}
	return zipLibraryMembers(append(members, extra...))
}
func zipLibraryMembers(members []cABILibraryMember) ([]byte, error) {
	var buffer bytes.Buffer
	bundle := zip.NewWriter(&buffer)
	for _, member := range members {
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

func buildBrowserLibrary(ctx context.Context, root, output string, exports []cbackend.CABIExport, options stableNativeOptions, abi cbackend.CABILibraryOptions, flags map[string]bool, diag *browserDiagnostic, stdout, stderr io.Writer) int {
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: target.Wasm32Emscripten}
	w, lock, _, code := loadForLowering(root, options.locked, policy, stderr)
	if code != ExitSuccess {
		return code
	}
	program, code := checkWorkspaceMIR(w, policy, "wasm32 scalar library", stderr)
	if code != ExitSuccess {
		return code
	}
	rootID, err := w.RootPackageID()
	if err != nil {
		return buildFailure(stderr, err)
	}
	for i := range exports {
		exports[i].Function = hir.QualifiedModulePath(rootID, exports[i].Function)
	}
	library, err := cbackend.EmitCABILibraryWithOptions(program, exports, cbackend.Profile{Target: target.Wasm32Emscripten, Dialect: cbackend.DialectC11}, abi)
	if err != nil {
		if diag != nil {
			diag.emission(err, exports, abi)
		}
		return buildFailure(stderr, err)
	}
	plan := cdriver.PlanBrowserLibrary(library, options.release)
	if flags["--bindings"] {
		plan.EnableBindings()
	}
	if flags["--plan"] {
		var report any = plan
		if flags["--frame-contract"] {
			report = map[string]any{"schema": "fairyc.browser-plan/v3", "build": plan, "frameContract": cdriver.FrameContracts()[plan.Profile]}
		}
		if err := json.NewEncoder(stdout).Encode(report); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	var metrics cdriver.BrowserCacheMetrics
	var result cdriver.BrowserLibrary
	if flags["--cache"] {
		result, metrics, err = plan.BuildBrowserLibraryCached(ctx)
	} else {
		result, err = plan.BuildBrowserLibrary(ctx)
	}
	if err != nil {
		return buildFailure(stderr, err)
	}
	members := make([]cABILibraryMember, 0, len(plan.Files))
	for _, name := range plan.Files {
		data, ok := result.Files[name]
		if !ok {
			return buildFailure(stderr, fmt.Errorf("missing planned browser file %s", name))
		}
		members = append(members, cABILibraryMember{name, data})
	}
	bundle, err := zipLibraryMembers(members)
	if err != nil {
		return buildFailure(stderr, err)
	}
	if err = publishBuildArtifactWithOptions(root, output, bundle, false, buildPublicationOptions{Mode: 0644, Context: ctx}); err != nil {
		return buildFailure(stderr, err)
	}
	if flags["--cache"] {
		if _, err = fmt.Fprintf(stdout, "wasm cache: %s, emcc_version=%d, compile_link=%d, node_verify=%d, cache_bytes=%d\n", metrics.Status, metrics.Probes, metrics.Links, metrics.Verifications, metrics.Bytes); err != nil {
			return outputError(stderr)
		}
	}
	if _, err = fmt.Fprintf(stdout, "built library: %s (%s, lock %s)\n", output, target.Wasm32Emscripten, lock); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
