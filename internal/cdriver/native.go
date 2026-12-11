package cdriver

import (
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"slices"
	"time"

	"github.com/0disoft/fairyc/internal/cruntime"
	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/windowsbuild"
)

// NativeTarget describes command-facing conventions without discovering a local compiler.
type NativeTarget struct {
	ID                        target.ID
	Platform                  string
	ExecutableSuffix          string
	Compilers                 []string
	ResultLabel               string
	RunInWorkspace            bool
	EmissionLabel             string
	ForbiddenExecutableSuffix string
}

type nativeAdapter struct {
	description NativeTarget
	resolve     func(string) (NativeToolchain, error)
}

var nativeAdapters = map[target.ID]nativeAdapter{
	target.AArch64AppleDarwin: {
		description: NativeTarget{ID: target.AArch64AppleDarwin, Platform: "Apple Silicon", Compilers: []string{"clang"}, ResultLabel: "status", RunInWorkspace: true, EmissionLabel: "Apple Silicon workspace", ForbiddenExecutableSuffix: ".exe"},
		resolve:     resolveAppleSilicon,
	},
	target.X8664WindowsMSVC: {
		description: NativeTarget{ID: target.X8664WindowsMSVC, Platform: "Windows", ExecutableSuffix: ".exe", ResultLabel: "result", EmissionLabel: "Windows target"},
		resolve:     resolveWindowsNative,
	},
	target.X8664LinuxGNU: {
		description: NativeTarget{ID: target.X8664LinuxGNU, Platform: "Linux", Compilers: []string{"gcc", "clang"}, ResultLabel: "status", RunInWorkspace: true, EmissionLabel: "Linux workspace", ForbiddenExecutableSuffix: ".exe"},
		resolve:     resolveLinuxNative,
	},
	target.AArch64LinuxGNU: {
		description: NativeTarget{ID: target.AArch64LinuxGNU, Platform: "ARM64 Linux", Compilers: []string{"gcc"}, ResultLabel: "status", RunInWorkspace: true, EmissionLabel: "Linux ARM64 workspace", ForbiddenExecutableSuffix: ".exe"},
		resolve:     resolveLinuxARM64Native,
	},
}

func LookupNativeTarget(id target.ID) (NativeTarget, bool) {
	adapter, found := nativeAdapters[id]
	description := adapter.description
	description.Compilers = slices.Clone(description.Compilers)
	return description, found
}

func NativeCompilerSupported(name string) bool {
	for _, adapter := range nativeAdapters {
		if slices.Contains(adapter.description.Compilers, name) {
			return true
		}
	}
	return false
}

func HostNativeTarget() (target.ID, error) {
	return hostNativeTarget(runtime.GOOS, runtime.GOARCH)
}

func hostNativeTarget(goos, goarch string) (target.ID, error) {
	support, found := target.DefaultNativeSupport(target.Host{OS: goos, Arch: goarch})
	if found {
		return support.ID, nil
	}
	return "", fmt.Errorf("native commands do not support host %s/%s", goos, goarch)
}

// NativeToolchain owns platform build, image validation, execution and trap receipts.
// ResolveNativeToolchain selects its implementation by target ID.
type NativeToolchain interface {
	Build(NativeBuildOptions) (NativeArtifact, error)
	Execute(NativeArtifact, NativeExecutionOptions) (NativeOutcome, error)
}

type NativeBuildOptions struct {
	Control                     NativeBuildControl
	Windows                     *windowsbuild.Project
	Linux                       *linuxbuild.Project
	Profile                     Profile
	UnitSource, RuntimeSource   string
	TrapControl                 bool
	Partitions                  *CPartitions
	OverlapRuntimePreprocessing bool
}

type NativeArtifact struct {
	Artifact
	TrapControl bool
}

type NativeExecutionOptions struct {
	Input            io.Reader
	Arguments        []string
	WorkingDirectory string
	Timeout          time.Duration
	RejectOutput     bool
}

type NativeOutcome struct {
	ExitCode                     int32
	Stdout, Stderr, TrapCategory string
	TrapLocation                 *TrapLocation
}

// NativeToolchainInfo describes the default toolchain without exposing its
// installation paths or environment.
type NativeToolchainInfo struct {
	Target     target.ID
	Compiler   string
	Version    string
	WindowsSDK string
	Libc       string
}

// InspectNativeToolchain uses native build discovery. An empty compiler selects the default.
func InspectNativeToolchain(id target.ID, compiler string) (NativeToolchainInfo, error) {
	resolved, err := ResolveNativeToolchain(id, compiler)
	if err != nil {
		return NativeToolchainInfo{}, err
	}
	switch toolchain := resolved.(type) {
	case windowsNativeToolchain:
		return NativeToolchainInfo{
			Target: id, Compiler: toolchain.toolchain.Name, Version: toolchain.toolchain.Version,
			WindowsSDK: toolchain.toolchain.SDKVersion,
		}, nil
	case linuxNativeToolchain:
		return NativeToolchainInfo{
			Target: id, Compiler: toolchain.toolchain.Name, Version: toolchain.toolchain.Version,
			Libc: toolchain.toolchain.Libc,
		}, nil
	case appleSiliconToolchain:
		return NativeToolchainInfo{Target: id, Compiler: toolchain.toolchain.Name, Version: toolchain.toolchain.Version}, nil
	default:
		return NativeToolchainInfo{}, fmt.Errorf("unknown native toolchain for %q", id)
	}
}

func ResolveNativeToolchain(id target.ID, compiler string) (result NativeToolchain, err error) {
	defer func() { err = driverError(ErrorToolchain, "ResolveNativeToolchain", err) }()
	adapter, found := nativeAdapters[id]
	if !found {
		return nil, fmt.Errorf("unsupported native target %q", id)
	}
	return adapter.resolve(compiler)
}

func validateNativeArtifact(artifact NativeArtifact, id target.ID) error {
	if artifact.Toolchain.Target != id {
		return fmt.Errorf("native artifact target %q does not match toolchain target %q", artifact.Toolchain.Target, id)
	}
	return nil
}

func classifyNativeOutcome(label string, exit int32, stdout, stderr, receipt string) (NativeOutcome, error) {
	outcome := NativeOutcome{ExitCode: exit, Stdout: stdout, Stderr: stderr}
	if receipt == "" {
		return outcome, nil
	}
	code, location, err := decodeTrapControl(exit, receipt)
	if err != nil {
		return NativeOutcome{}, fmt.Errorf("%s executable produced invalid trap control data: %w", label, err)
	}
	outcome.TrapCategory, _ = NativeTrapCategory(code)
	outcome.TrapLocation = location
	return outcome, nil
}

func finishNativeOutcome(label string, exit int32, stdout, stderr, receipt string, options NativeExecutionOptions) (NativeOutcome, error) {
	outcome, err := classifyNativeOutcome(label, exit, stdout, stderr, receipt)
	if err != nil {
		return NativeOutcome{}, err
	}
	if options.RejectOutput && (stdout != "" || stderr != "") {
		return NativeOutcome{}, fmt.Errorf("%s executable produced unexpected output", label)
	}
	return outcome, nil
}

// NativeTrapExitBase is shared by support-source generation and receipt validation.
const NativeTrapExitBase = cruntime.NativeTrapExitBase

func NativeTrapCategory(code uint8) (string, bool) {
	categories := [...]string{"", "bounds", "integer-overflow", "division-by-zero", "signed-division-overflow", "invalid-shift", "assertion-failed", "unreachable"}
	if code == 0 || int(code) >= len(categories) {
		return "", false
	}
	return categories[code], true
}

func linuxArchiver(id target.ID) string {
	if id == target.AArch64LinuxGNU && runtime.GOARCH == "amd64" {
		return "aarch64-linux-gnu-ar"
	}
	return "ar"
}

// NativeInspection separates compiler and archive tool discovery. An absent
// archiver need not prevent application builds.
type NativeInspection struct {
	Compiler      NativeToolchainInfo
	Archiver      string
	ArchiverFound bool
}

func InspectNativeSupport(support target.NativeSupport) (NativeInspection, error) {
	var result NativeInspection
	host := target.Host{OS: runtime.GOOS, Arch: runtime.GOARCH}
	if !support.CanBuildFrom(host) {
		return result, fmt.Errorf("cannot build %s on %s/%s", support.ID, host.OS, host.Arch)
	}
	if host.OS == "linux" {
		result.Archiver = linuxArchiver(support.ID)
		_, err := exec.LookPath(result.Archiver)
		result.ArchiverFound = err == nil
	}
	compiler := ""
	if support.OptIn {
		native, ok := LookupNativeTarget(support.ID)
		if !ok || len(native.Compilers) != 1 {
			return result, fmt.Errorf("no unique preview compiler for %s", support.ID)
		}
		compiler = native.Compilers[0]
	}
	info, err := InspectNativeToolchain(support.ID, compiler)
	result.Compiler = info
	return result, err
}
