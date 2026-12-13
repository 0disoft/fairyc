package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/target"
)

func runLayout(args []string, root string, out, stderr io.Writer) int {
	id := target.X8664LinuxGNU
	name := ""
	asJSON, explicit := false, false
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch {
		case arg == "--json" && !asJSON:
			asJSON = true
		case arg == "--target" && !explicit && len(args) > 0:
			explicit = true
			id = target.ID(args[0])
			args = args[1:]
		case name == "" && !strings.HasPrefix(arg, "-"):
			name = arg
		default:
			return invocationError(stderr, "layout expects <struct> [--target <id>] [--json]")
		}
	}
	profile, ok := workspaceEmissionProfile(id)
	if name == "" || !ok {
		return invocationError(stderr, "layout requires a struct name and a known target")
	}
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: id}
	w, _, _, code := loadForLowering(root, false, policy, stderr)
	if code != ExitSuccess {
		return code
	}
	program, code := checkWorkspaceMIR(w, policy, "struct layout", stderr)
	if code != ExitSuccess {
		return code
	}
	result, err := cbackend.StructLayout(program, name, profile)
	if err != nil {
		return packageFailure(stderr, err)
	}
	if asJSON {
		err = json.NewEncoder(out).Encode(struct {
			Schema string    `json:"schema"`
			Target target.ID `json:"target"`
			Name   string    `json:"name"`
			layout.Result
		}{"fairyc.layout/v1", id, name, result})
	} else {
		var b strings.Builder
		fmt.Fprintf(&b, "%s (%s)\nsize %d bytes, alignment %d bytes\noffset  size  align  field\n", name, id, result.SizeBytes, result.AlignmentBytes)
		for _, f := range result.Fields {
			fmt.Fprintf(&b, "%6d %5d %6d  %s\n", f.OffsetBytes, f.SizeBytes, f.AlignmentBytes, f.Name)
		}
		for _, p := range result.Padding {
			fmt.Fprintf(&b, "padding at %d, %d bytes\n", p.OffsetBytes, p.SizeBytes)
		}
		_, err = io.WriteString(out, b.String())
	}
	if err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
