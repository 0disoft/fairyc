package cli

import (
	"encoding/json"
	"fmt"
	"github.com/0disoft/fairyc/internal/hir"
	"io"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
)

func runLayout(args []string, root string, out, stderr io.Writer) int {
	id := target.X8664LinuxGNU
	name := ""
	var soa uint64
	asJSON, explicit, analyze := false, false, false
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch {
		case arg == "--soa" && soa == 0 && len(args) > 0:
			n, e := strconv.ParseUint(args[0], 10, 64)
			if e != nil || n == 0 || n > hir.MaxExecutableFixedArrayElements {
				return invocationError(stderr, "invalid column length")
			}
			soa = n
			args = args[1:]
		case arg == "--analyze" && !analyze:
			analyze = true
		case arg == "--json" && !asJSON:
			asJSON = true
		case arg == "--target" && !explicit && len(args) > 0:
			explicit = true
			id = target.ID(args[0])
			args = args[1:]
		case name == "" && !strings.HasPrefix(arg, "-"):
			name = arg
		default:
			return invocationError(stderr, "layout expects <struct> [--analyze] [--target <id>] [--json]")
		}
	}
	profile, ok := workspaceEmissionProfile(id)
	browser := id == target.Wasm32Emscripten
	if browser && (soa != 0 || analyze) {
		return invocationError(stderr, "browser layout supports natural records only, without --soa or --analyze")
	}
	if name == "" || (!browser && !ok) {
		return invocationError(stderr, "layout requires a struct name and a known target")
	}
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: id}
	w, _, _, code := loadForLowering(root, false, policy, stderr)
	if code != ExitSuccess {
		return code
	}
	var program mir.Program
	var result layout.Result
	var err error
	if browser {
		records, e := workspacecompiler.BrowserRecords(w)
		if e != nil {
			return packageFailure(stderr, e)
		}
		result, err = cbackend.BrowserStructLayout(records, name)
	} else {
		program, code = checkWorkspaceMIR(w, policy, "struct layout", stderr)
		if code != ExitSuccess {
			return code
		}
		result, err = cbackend.StructLayout(program, name, profile)
	}
	if err != nil {
		return packageFailure(stderr, err)
	}
	if soa != 0 {
		if asJSON || analyze {
			return invocationError(stderr, "--soa emits Fairy C source only")
		}
		for _, s := range program.StructTypes {
			if s.Name != name && s.Type.String() != name {
				continue
			}
			short := s.Name
			if i := strings.LastIndex(short, "::"); i >= 0 {
				short = short[i+2:]
			}
			var columns strings.Builder
			fmt.Fprintf(&columns, "@layout(C)\nstruct %sColumns {\n", short)
			for _, f := range s.Fields {
				if !hir.FixedArrayScalarElement(f.Type) {
					return invocationError(stderr, "--soa requires executable fixed-array scalar fields")
				}
				fmt.Fprintf(&columns, "    %s: [%d]%s\n", f.Name, soa, f.Type)
			}
			columns.WriteString("}\n")
			_, err = io.WriteString(out, columns.String())
			break
		}
	} else if analyze {
		plan := layout.Analyze(result)
		if asJSON {
			err = json.NewEncoder(out).Encode(struct {
				Schema string    `json:"schema"`
				Target target.ID `json:"target"`
				Name   string    `json:"name"`
				layout.AccessPlan
			}{"fairyc.layout-analysis/v1", id, name, plan})
		} else {
			var b strings.Builder
			fmt.Fprintf(&b, "%s (%s) padding %d bytes, isolated on %d-byte lines %t\n", name, id, plan.Padding, plan.Line, plan.Isolated)
			for _, c := range plan.Columns {
				fmt.Fprintf(&b, "%s record stride %d, column stride %d\n", c.Name, c.RecordStride, c.ColumnStride)
			}
			if plan.Saved > 0 {
				fmt.Fprintf(&b, "Alternative order for a new type saves %d bytes: %s\n", plan.Saved, strings.Join(plan.Candidate, ", "))
			}
			_, err = io.WriteString(out, b.String())
		}
	} else if asJSON {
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
