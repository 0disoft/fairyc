package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"runtime"

	"github.com/0disoft/fairyc/internal/desktopapp"
)

func desktopDeclared(root string) (bool, error) { return desktopapp.Declared(root) }
func prepareDesktopBuild(root string) error     { return desktopapp.PrepareBuild(root) }
func prepareDesktopBuildContext(ctx context.Context, root string) error {
	return desktopapp.PrepareBuildContext(ctx, root)
}

func runStablePackage(ctx context.Context, arguments []string, root string, stdout, stderr io.Writer) int {
	options := stableNativeOptions{release: true}
	flags := []flagDefinition{{Name: "--locked", Kind: flagSwitch}, {Name: "--json", Kind: flagSwitch}}
	seen, err := parseCommandFlags(arguments, flagSchema{Command: "package", Flags: append(flags, nativeDeadlineFlags...)}, func(flag, value string) error {
		if flag != "--locked" && flag != "--json" {
			return applyNativeDeadline("package", &options.control, flag, value)
		}
		return nil
	})
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return invocationError(stderr, "package currently supports Windows amd64 desktop projects only")
	}
	declared, err := desktopDeclared(root)
	if err != nil {
		return desktopPackageFailure(stderr, "invalid app.toml/fairy.windows.json", ExitPackageFailure)
	}
	if !declared {
		return invocationError(stderr, "package requires a Win32 desktop project with app.toml and fairy.windows.json")
	}
	packager, err := desktopapp.SelectPackager(root)
	if err != nil {
		var config *desktopapp.PackagingConfigError
		if errors.As(err, &config) {
			return desktopPackageFailure(stderr, err.Error(), ExitPackageFailure)
		}
		return desktopPackageFailure(stderr, err.Error(), ExitBuildFailure)
	}
	options.locked = seen["--locked"]
	executable, code := buildStableNative(ctx, options, root, io.Discard, stderr)
	if code != ExitSuccess {
		return code
	}
	report, err := packager.Package(executable)
	if err != nil {
		return desktopPackageFailure(stderr, err.Error(), ExitBuildFailure)
	}
	if seen["--json"] {
		if err = json.NewEncoder(stdout).Encode(report); err != nil {
			return outputError(stderr)
		}
	} else {
		if _, err = fmt.Fprintf(stdout, "packaged: %s (unsigned, release, local only)\n", report.Archive); err != nil {
			return outputError(stderr)
		}
	}
	return ExitSuccess
}
func desktopPackageFailure(stderr io.Writer, message string, code int) int {
	if _, err := fmt.Fprintf(stderr, "fairyc: %s\n", message); err != nil {
		return ExitInternalFailure
	}
	return code
}
