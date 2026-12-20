package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/0disoft/fairyc/internal/target"
)

func runTargets(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) != 0 {
		return invocationError(stderr, "command \"targets\" does not accept arguments")
	}
	specs := target.All()
	if len(specs) == 0 {
		return internalError(stderr)
	}
	var output strings.Builder
	for index, spec := range specs {
		if err := target.Validate(spec); err != nil {
			return internalError(stderr)
		}
		if index > 0 {
			output.WriteByte('\n')
		}
		fmt.Fprintf(&output, "%s\n", spec.ID)
		fmt.Fprintf(&output, "  schema: %s\n", spec.SchemaVersion)
		fmt.Fprintf(&output, "  emission subset: %s\n", spec.Evidence.EmissionSubset)
		fmt.Fprintf(&output, "  emittable: %s\n", yesNo(spec.Evidence.Emittable))
		fmt.Fprintf(&output, "  conformant: %s\n", yesNo(spec.Evidence.Conformant))
		fmt.Fprintf(&output, "  supported: %s\n", yesNo(spec.Evidence.Supported))
		output.WriteString("  missing evidence:\n")
		for _, missing := range spec.Evidence.Missing {
			fmt.Fprintf(&output, "    - %s\n", missing)
		}
	}
	if _, err := io.WriteString(stdout, output.String()); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func runTargetSpec(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) != 1 {
		return invocationError(stderr, "experimental command \"target-spec\" expects exactly one target id")
	}
	spec, found := target.Lookup(target.ID(arguments[0]))
	if !found {
		return invocationError(stderr, fmt.Sprintf("experimental command \"target-spec\" does not know target %q", arguments[0]))
	}
	if err := target.Validate(spec); err != nil {
		return internalError(stderr)
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(spec); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

// Stop before workspace loading and tool discovery. Program arguments after
// the separator belong to the executable, even if they look like flags.
func targetRestriction(args []string) string {
	if len(args) >= 3 && args[0] == "experimental" && args[1] == "build-lib" {
		return ""
	}
	if browserSourceCheck(args) {
		return ""
	}
	if len(args) == 0 {
		return ""
	}
	if args[0] == "experimental" {
		args = args[1:]
		if len(args) == 0 {
			return ""
		}
	}
	switch args[0] {
	case "doctor-target":
		if len(args) == 2 {
			return unavailableTarget(target.ID(args[1]))
		}
	case "doctor", "check", "build", "run", "emit", "inspect", "build-lib",
		"build-target", "run-target", "exec-target", "check-workspace-cache",
		"check-workspace-session", "build-workspace", "run-workspace",
		"emit-c", experimentalWorkspaceCCommand, experimentalWorkspaceCXXCommand:
	default:
		return ""
	}
	for i := 1; i+1 < len(args); i++ {
		if args[i] == "--" {
			break
		}
		if args[i] == "--target" {
			if reason := unavailableTarget(target.ID(args[i+1])); reason != "" {
				return reason
			}
		}
	}
	return ""
}

func unavailableTarget(id target.ID) string {
	policy := target.Operations(id, target.Host{})
	if policy.Reason == "" {
		return ""
	}
	return fmt.Sprintf("target %q: %s (planned tool: %s); use experimental target-spec %s or capabilities --target %s", id, policy.Reason, policy.Tool, id, id)
}

func browserSourceCheck(args []string) bool {
	return len(args) == 3 && args[0] == "check" && args[1] == "--target" && args[2] == string(target.Wasm32Emscripten)
}

func runBrowserSourceCheck(root string, stdout, stderr io.Writer) int {
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: target.Wasm32Emscripten}
	w, _, _, code := loadForLowering(root, false, policy, stderr)
	if code != ExitSuccess {
		return code
	}
	if _, code = checkWorkspaceMIR(w, policy, "browser source check", stderr); code != ExitSuccess {
		return code
	}
	if _, err := fmt.Fprintf(stdout, "check ok: %s (verified MIR, no code generation)\n", target.Wasm32Emscripten); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
