package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"strings"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/target"
)

func runDoctor(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) > 0 && arguments[0] == "--target" {
		if len(arguments) != 2 && !(len(arguments) == 3 && arguments[2] == "--json") {
			return invocationError(stderr, "doctor --target requires a target id and optional --json")
		}
		if id := target.ID(arguments[1]); id == target.RISCV64LinuxGNU || id == target.RISCV64NoneELF {
			return doctorRV(id, len(arguments) == 3, stdout, stderr)
		}
		support, found := target.LookupNativeSupport(target.ID(arguments[1]))
		if !found {
			return invocationError(stderr, fmt.Sprintf("unknown doctor target %q", arguments[1]))
		}
		return reportTargetSupport(support, len(arguments) == 3, stdout, stderr)
	}
	if len(arguments) != 0 {
		return invocationError(stderr, `command "doctor" does not accept arguments`)
	}
	return reportDoctor(runtime.GOOS+"/"+runtime.GOARCH, inspectDoctorHost, stdout, stderr)
}

func runDoctorTarget(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) != 1 {
		return invocationError(stderr, `experimental command "doctor-target" expects exactly one opt-in target id`)
	}
	id := target.ID(arguments[0])
	support, found := target.LookupNativeSupport(id)
	if !found || !support.OptIn {
		return invocationError(stderr, fmt.Sprintf(`experimental command "doctor-target" does not know opt-in target %q`, id))
	}
	native, found := cdriver.LookupNativeTarget(id)
	if !found || len(native.Compilers) != 1 {
		return internalError(stderr)
	}
	return reportDoctor(runtime.GOOS+"/"+runtime.GOARCH, func() (cdriver.NativeToolchainInfo, error) {
		return cdriver.InspectNativeToolchain(id, native.Compilers[0])
	}, stdout, stderr)
}

func inspectDoctorHost() (cdriver.NativeToolchainInfo, error) {
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		return cdriver.NativeToolchainInfo{}, err
	}
	info, err := cdriver.InspectNativeToolchain(id, "")
	if err != nil && id == target.X8664WindowsMSVC {
		return info, fmt.Errorf("%w. Install or repair Visual Studio Build Tools with the Desktop development with C++ workload and the Windows SDK", err)
	}
	return info, err
}

func reportDoctor(host string, inspect func() (cdriver.NativeToolchainInfo, error), stdout, stderr io.Writer) int {
	info, err := inspect()
	if err != nil {
		// Toolchain subprocess diagnostics can contain terminal control bytes.
		if _, err := fmt.Fprintf(stderr, "fairyc: doctor: %s: %q\n", host, err.Error()); err != nil {
			return ExitInternalFailure
		}
		return ExitBuildFailure
	}

	var output strings.Builder
	fmt.Fprintf(&output, "host: %s\nnative target: %s\ncompiler: %s\ncompiler version: %q\n", host, info.Target, info.Compiler, info.Version)
	if info.WindowsSDK != "" {
		fmt.Fprintf(&output, "Windows SDK: %s\n", info.WindowsSDK)
	}
	if info.Libc != "" {
		fmt.Fprintf(&output, "libc: %s\n", info.Libc)
	}
	if _, err := io.WriteString(stdout, output.String()); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

type doctorTargetReport struct {
	StableBuildPolicy cdriver.BuildPolicy `json:"stableBuildPolicy"`
	Schema            string              `json:"schema"`
	Host              target.Host         `json:"host"`
	Target            target.ID           `json:"target"`
	TargetHost        target.Host         `json:"targetHost"`
	target.NativeCapabilities
	CompilerReady bool   `json:"compilerReady"`
	Compiler      string `json:"compiler,omitempty"`
	Version       string `json:"compilerVersion,omitempty"`
	Libc          string `json:"libc,omitempty"`
	WindowsSDK    string `json:"windowsSdk,omitempty"`
	Archiver      string `json:"archiver,omitempty"`
	ArchiverFound *bool  `json:"archiverFound,omitempty"`
	Diagnostic    string `json:"diagnostic,omitempty"`
}

func reportTargetSupport(support target.NativeSupport, asJSON bool, stdout, stderr io.Writer) int {
	host := target.Host{OS: runtime.GOOS, Arch: runtime.GOARCH}
	tools, err := cdriver.InspectNativeSupport(support)
	info := tools.Compiler
	report := doctorTargetReport{
		StableBuildPolicy: cdriver.StableBuildPolicy(support.ID, info.Compiler),
		Schema:            "fairyc.doctor-target/v1", Host: host, Target: support.ID, TargetHost: support.Host,
		NativeCapabilities: support.Capabilities(host), CompilerReady: err == nil,
		Compiler: info.Compiler, Version: info.Version, Libc: info.Libc, WindowsSDK: info.WindowsSDK,
	}
	if tools.Archiver != "" {
		report.Archiver, report.ArchiverFound = tools.Archiver, &tools.ArchiverFound
	}
	if err != nil {
		report.Diagnostic = safeDisplayText(err.Error())
	} else if tools.Archiver != "" && !tools.ArchiverFound {
		report.Diagnostic = "static library builds require " + tools.Archiver + " on PATH"
	}
	if asJSON {
		if err := json.NewEncoder(stdout).Encode(report); err != nil {
			return outputError(stderr)
		}
	} else {
		var out strings.Builder
		fmt.Fprintf(&out, "host: %s/%s\ntarget: %s\nbuild: %s\nexecution: %s (%s/%s)\ndistribution: %s\n", host.OS, host.Arch, support.ID, report.Build, report.Execution, support.Host.OS, support.Host.Arch, report.Distribution)
		fmt.Fprintln(&out, "stable build:", buildPolicyText(report.StableBuildPolicy))
		if report.RequiresPhysicalValidation {
			out.WriteString("release evidence: physical host validation required\n")
		}
		if report.CompilerReady {
			fmt.Fprintf(&out, "compiler: %s %q\n", info.Compiler, info.Version)
		}
		if info.Libc != "" {
			fmt.Fprintf(&out, "libc: %s\n", info.Libc)
		}
		if info.WindowsSDK != "" {
			fmt.Fprintf(&out, "Windows SDK: %s\n", info.WindowsSDK)
		}
		if tools.Archiver != "" {
			fmt.Fprintf(&out, "archiver: %s (found: %t)\n", tools.Archiver, tools.ArchiverFound)
		}
		if report.Diagnostic != "" {
			fmt.Fprintf(&out, "diagnostic: %q\n", report.Diagnostic)
		}
		if _, err := io.WriteString(stdout, out.String()); err != nil {
			return outputError(stderr)
		}
	}
	if report.Diagnostic != "" {
		return ExitBuildFailure
	}
	return ExitSuccess
}

func buildPolicyText(p cdriver.BuildPolicy) string {
	text := fmt.Sprintf("compiler=%s sourceLock=%t nativeLock=%t finalImageCache=%t reviewEvidence=%t", p.Compiler, p.SourceLock, p.NativeLock, p.FinalImageCache, p.ReviewEvidence)
	if p.Reason != "" {
		text += fmt.Sprintf(" policyReason=%s suggestion=%q", p.Reason, p.Suggestion)
	}
	return text
}
