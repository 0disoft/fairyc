package cli

import (
	"fmt"
	"io"
	"runtime"
	"strings"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/target"
)

func runDoctor(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) != 0 {
		return invocationError(stderr, `command "doctor" does not accept arguments`)
	}
	return reportDoctor(runtime.GOOS+"/"+runtime.GOARCH, inspectDoctorHost, stdout, stderr)
}

func inspectDoctorHost() (cdriver.NativeToolchainInfo, error) {
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		return cdriver.NativeToolchainInfo{}, err
	}
	info, err := cdriver.InspectNativeToolchain(id)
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
