package cdriver

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
)

// HeaderReview retains the Clang spelling. A declaration is not a grant of ownership.
func HeaderReview(ctx context.Context, path string) ([]byte, error) {
	return HeaderReviewTarget(ctx, path, "")
}
func HeaderReviewTarget(ctx context.Context, path, target string) ([]byte, error) {
	rows, err := HeaderDeclarations(ctx, path, target)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(map[string]any{"schema": "fairyc.header-review/v1", "declarations": rows, "target": target}, "", "  ")
}
func HeaderDeclarations(ctx context.Context, path, target string) ([]HeaderDeclaration, error) {
	unit, err := readHeaderTarget(ctx, path, target)
	if err != nil {
		return nil, err
	}
	layouts, e := recordLayouts(ctx, path, target)
	if e != nil {
		return nil, e
	}
	abi, err := headerABI(target, unit)
	if err != nil {
		return nil, err
	}
	rows := []HeaderDeclaration{}
	anonymous := map[string][]HeaderMember{}
	for _, d := range unit.Inner {
		if d.IsImplicit || d.Loc.IncludedFrom != nil {
			continue
		}
		switch d.Kind {
		case "FunctionDecl", "RecordDecl", "EnumDecl", "TypedefDecl":
		default:
			continue
		}
		row := HeaderDeclaration{Candidate: abi.reviewCandidate(d), Name: d.Name, Kind: d.Kind, Type: d.Type.QualType, RequiresReview: true}
		if a, ok := layouts[d.Name]; ok && d.Kind == "RecordDecl" && d.TagUsed == "struct" && len(d.Inner) > 0 {
			row.Layout = &a
			expected, valid := abi.record(d)
			if !valid || expected.Size != a.Size || expected.Alignment != a.Alignment || !slices.Equal(expected.Fields, a.Fields) {
				row.Candidate = ""
			}
		}
		if d.Kind == "RecordDecl" && row.Layout == nil {
			row.Candidate = ""
		}
		for _, m := range d.Inner {
			switch m.Kind {
			case "FieldDecl", "EnumConstantDecl", "ParmVarDecl":
				member := HeaderMember{Name: m.Name, Type: m.Type.QualType, Bitfield: m.IsBitfield}
				if m.IsBitfield || m.Kind == "EnumConstantDecl" {
					member.ConstantValue = m.integerConstant()
				}
				row.Members = append(row.Members, member)
			}
		}
		// A typedef can give an otherwise unnamed declaration its only
		// reviewable identity. Use Clang's link, never declaration order or
		// the synthetic spelling "struct Alias". Keep IDs out of the report.
		if d.Name == "" && d.ID != "" && (d.Kind == "RecordDecl" || d.Kind == "EnumDecl") {
			anonymous[d.ID] = row.Members
		}
		if d.Kind == "TypedefDecl" {
			for node := &d; len(node.Inner) == 1; {
				node = &node.Inner[0]
				if node.Kind == "TypedefType" {
					break
				}
				if node.OwnedTagDecl != nil {
					row.Members = anonymous[node.OwnedTagDecl.ID]
					break
				}
			}
		}
		if row.Candidate == "" && d.Kind != "TypedefDecl" {
			row.Reason = "unsupported declaration"
			if d.macro() {
				row.Reason = "macro expansion"
			} else if strings.Contains(d.Type.QualType, "__attribute__") {
				row.Reason = "unsupported calling convention or attribute"
			} else if d.Kind == "RecordDecl" {
				row.Reason = "unsupported or unverified record layout"
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// Clang reports the evaluated width or explicit discriminant as decimal
// text. Preserve all digits and unwrap enum conversions, never operands of
// a compound expression or the address-dependent AST node identifiers.
func (d cDecl) integerConstant() string {
	for _, expr := range d.Inner {
		for expr.Kind == "ImplicitCastExpr" && len(expr.Inner) == 1 {
			expr = expr.Inner[0]
		}
		if expr.Kind == "ConstantExpr" {
			var value string
			if json.Unmarshal(expr.Value, &value) == nil {
				return value
			}
		}
	}
	return ""
}

type HeaderMember struct {
	ConstantValue string `json:"constantValue,omitempty"`
	Name, Type    string
	Bitfield      bool
}
type HeaderDeclaration struct {
	Layout           *recordABI `json:"layout,omitempty"`
	Name, Kind, Type string
	Members          []HeaderMember
	RequiresReview   bool
	Reason           string `json:"reason,omitempty"`
	Candidate        string `json:"candidate,omitempty"`
}

type handleSpec struct {
	Parameters                                                      []json.RawMessage
	Type, Factory, Acquire, Release, Parent, Output, Consume, Close string
	Pointee                                                         string
	Effects                                                         []string
	Success                                                         *int32
}

type handlePlan struct {
	Schema    string
	Resources []handleSpec
}

func loadHandlePlan(path string) (handlePlan, error) {
	var plan handlePlan
	f, err := os.Open(path)
	if err != nil {
		return plan, err
	}
	defer f.Close()
	if st, e := f.Stat(); e != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return plan, fmt.Errorf("invalid binding contract file")
	}

	dec := json.NewDecoder(io.LimitReader(f, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&plan); err != nil {
		return plan, err
	}
	if dec.Decode(new(any)) != io.EOF || (plan.Schema != "fairyc.handles/v1" && plan.Schema != "fairyc.handles/v2" && plan.Schema != "fairyc.handles/v3") || len(plan.Resources) == 0 {
		return plan, fmt.Errorf("invalid handles contract")
	}
	return plan, nil
}

// ResourceBindings accepts status and owned-pointer factories with exact
// void handle ABI. The caller must supply every ownership decision.
func ResourceBindings(ctx context.Context, header, path string) (string, error) {
	plan, err := loadHandlePlan(path)
	if err != nil {
		return "", err
	}
	return renderHandlePlan(ctx, header, "", plan)
}
func renderHandlePlan(ctx context.Context, header, target string, plan handlePlan) (string, error) {
	unit, err := readHeaderTarget(ctx, header, target)
	if err != nil {
		return "", err
	}
	return renderHandleUnit(ctx, header, target, plan, unit)
}

func renderHandleUnit(ctx context.Context, header, target string, plan handlePlan, unit cDecl) (string, error) {
	abi, err := headerABI(target, unit)
	if err != nil {
		return "", err
	}
	signatures := cSignatures(unit)
	seen, owners := map[string]bool{}, map[string]string{}
	closable := map[string]bool{}
	var result strings.Builder
	for _, r := range plan.Resources {
		var out strings.Builder
		pointee := "void"
		effects := "@effects(filesystem)\n"
		success := int32(0)
		if plan.Schema != "fairyc.handles/v1" {
			if r.Effects == nil {
				return "", fmt.Errorf("explicit effects required")
			}
			effects = ""
			for _, name := range r.Effects {
				if _, ok := hir.ParseEffect(name); !ok {
					return "", fmt.Errorf("unknown effect %q", name)
				}
			}
			if len(r.Effects) > 0 {
				effects = "@effects(" + strings.Join(r.Effects, ", ") + ")\n"
			}
			if r.Pointee != "" && r.Pointee != "void" {
				if !bindingName(strings.TrimPrefix(r.Pointee, "struct ")) {
					return "", fmt.Errorf("invalid pointee")
				}
				pointee = r.Pointee
			}
			if r.Success != nil {
				if r.Output != "out_owned" || r.Consume == "consume_success" {
					return "", fmt.Errorf("conditional contracts require zero success")
				}
				success = *r.Success
			}
		} else if r.Effects != nil || r.Success != nil || r.Pointee != "" {
			return "", fmt.Errorf("use handles/v2")
		}
		emit := func() { result.WriteString(strings.ReplaceAll(out.String(), "@effects(filesystem)\n", effects)) }

		for _, name := range []string{r.Type, r.Factory, r.Acquire, r.Release} {
			if !fairyBindingName(name) || seen[name] {
				return "", fmt.Errorf("invalid or duplicate binding %q", name)
			}
			seen[name] = true
		}
		if r.Close != "" {
			if !fairyBindingName(r.Close) || seen[r.Close] || r.Output == "owned" {
				return "", fmt.Errorf("expected unique close name and status release")
			}
			seen[r.Close] = true
		}
		if r.Parameters != nil && (plan.Schema == "fairyc.handles/v1" || r.Output == "descriptor" || len(r.Parameters) > 16) {
			return "", fmt.Errorf("expected up to 16 handle parameters")
		}
		a, e := abi.factoryParameters(plan.Schema, r.Parameters)
		if e != nil {
			return "", e
		}
		params, args := a.wrapper, a.args
		cParams := strings.Join(a.types, ", ")
		if r.Output == "descriptor" {
			if plan.Schema == "fairyc.handles/v1" || r.Close != "" || r.Parent != "" || r.Pointee != "" || r.Consume != "consume" || signatures[r.Acquire] != "int (void)" || signatures[r.Release] != "int (int)" {
				return "", fmt.Errorf("expected descriptor adapter")
			}
			fmt.Fprintf(&out, `@effects(filesystem)
extern C %[1]s() -> i32
@effects(filesystem)
extern C %[2]s(fd: i32) -> i32
@effects(filesystem)
export resource %[3]s {
    fd: i32
    drop {
        _: i32 = unsafe { %[2]s(self.fd) }
    }
}
@effects(filesystem)
export %[4]s() -> result[%[3]s, i32] {
    fd := unsafe { %[1]s() }
    if fd < 0 { return .err(fd) }
    return .ok(%[3]s { fd: fd })
}

`, r.Acquire, r.Release, r.Type, r.Factory)
			emit()
			continue
		}
		if r.Output == "owned" {
			if cParams == "" {
				cParams = "void"
			}
			if r.Parent != "" || signatures[r.Acquire] != pointee+" *("+cParams+")" || signatures[r.Release] != "void ("+pointee+" *)" || r.Consume != "consume" {
				return "", fmt.Errorf("expected owned void pointer factory and unconditional void release for %s", r.Type)
			}
			owners[r.Type] = pointee
			fmt.Fprintf(&out, `@effects(filesystem)
%[7]sextern C %[1]s(%[8]s) -> owned *void
@effects(filesystem)
@ffi_consume(handle)
extern C %[2]s(handle: *void)

@effects(filesystem)
export resource %[3]s {
    handle: *void
    drop {
        if self.handle != null {
            unsafe { %[2]s(self.handle) }
        }
    }
}

@effects(filesystem)
export %[4]s(%[5]s) -> result[%[3]s, i32] {
%[9]s    raw := unsafe { %[1]s(%[6]s) }
    item := %[3]s { handle: raw }
    if item.handle == null { return .err(-1) }
    return .ok(move item)
}

`, r.Acquire, r.Release, r.Type, r.Factory, strings.Join(params, ", "), strings.Join(args, ", "), a.borrow, strings.Join(a.foreign, ", "), a.guard)
			emit()
			continue
		}
		if (r.Output != "out_owned" && r.Output != "out_owned_success") || (r.Consume != "consume" && r.Consume != "consume_success") {
			return "", fmt.Errorf("explicit acquisition and release modes required")
		}
		closable[r.Type] = r.Close != ""
		guard := ""
		if closable[r.Parent] {
			guard = "    if owner.handle == null { return .err(-1) }\n"
		}
		sig := "int (" + pointee + " **)"
		var parent, borrow, depends, param, arg string
		if r.Parent != "" {
			if owners[r.Parent] == "" {
				return "", fmt.Errorf("declare parent %s first", r.Parent)
			}
			sig = "int (" + owners[r.Parent] + " *, " + pointee + " **)"
			parent = "parent: *void, "
			borrow = "@ffi_borrow(parent)\n"
			depends = "@depends_on(owner)\n"
			param = "owner: view " + r.Parent
			arg = "owner.handle, "
		}
		if len(params) > 0 {
			sig = strings.TrimSuffix(sig, pointee+" **)") + cParams + ", " + pointee + " **)"
			parent += strings.Join(a.foreign, ", ") + ", "
			if param != "" {
				param += ", "
			}
			param += strings.Join(params, ", ")
			arg += strings.Join(args, ", ") + ", "
		}
		if signatures[r.Acquire] != sig || signatures[r.Release] != "int ("+pointee+" *)" {
			return "", fmt.Errorf("unexpected handle ABI for %s / %s", r.Acquire, r.Release)
		}
		owners[r.Type] = pointee
		fmt.Fprintf(&out, "@effects(filesystem)\n%s@ffi_%s(output)\nextern C %s(%soutput: **void) -> i32\n", borrow+a.borrow, r.Output, r.Acquire, parent)
		fmt.Fprintf(&out, "@effects(filesystem)\n@ffi_%s(handle)\nextern C %s(handle: *void) -> i32\n", r.Consume, r.Release)
		fmt.Fprintf(&out, `
@effects(filesystem)
export resource %s {
    handle: *void
    drop {
        if self.handle != null {
            _: i32 = unsafe { %s(self.handle) }
        }
    }
}

%s@effects(filesystem)
export %s(%s) -> result[%s, i32] {
%s    var raw: *void = null
    status := unsafe { %s(%sedit raw as **void) }
`, r.Type, r.Release, depends, r.Factory, param, r.Type, guard+a.guard, r.Acquire, arg)
		if r.Output == "out_owned_success" {
			fmt.Fprintf(&out, "    if status != %d { return .err(status) }\n", success)
		}
		fmt.Fprintf(&out, "    item := %s { handle: raw }\n", r.Type)
		if r.Output == "out_owned" {
			fmt.Fprintf(&out, "    if status != %d { return .err(status) }\n", success)
		}
		out.WriteString("    if item.handle == null { return .err(-1) }\n    return .ok(move item)\n}\n\n")
		if r.Close != "" {
			before, after := "", ""
			failure := "    if status != 0 { return .err(status) }\n"
			if r.Consume == "consume_success" {
				before = failure
			} else {
				after = failure
			}
			fmt.Fprintf(&out, `@effects(filesystem)
export %s(value: edit %s) -> result[bool, i32] {
    if value.handle == null { return .ok(false) }
    raw := value.handle
    status := unsafe { %s(raw) }
%s    empty: *void = null
    value.handle = empty
%s    return .ok(true)
}

`, r.Close, r.Type, r.Release, before, after)
		}
		emit()
	}
	selected := map[string]bool{}
	for _, r := range plan.Resources {
		selected[r.Acquire] = true
		selected[r.Release] = true
	}
	if err := abi.verify(ctx, header, unit, selected, nil); err != nil {
		return "", err
	}
	return result.String(), nil
}

// Suggestions only. No guessed layouts for unions, packed fields, enum
// discriminants, pointers inside records or calling-convention attributes.
func (abi bindingABI) reviewCandidate(d cDecl) string {
	if !fairyBindingName(d.Name) || d.macro() || (len(d.Inner) == 0 && d.Kind != "FunctionDecl") {
		return ""
	}
	types := maps.Clone(abi.types)
	maps.Copy(types, map[string]string{"void *": "*void", "void **": "**void", "const uint8_t *": "*const u8", "const unsigned char *": "*const u8", "const void *": "*const void", "void": "void"})
	var b strings.Builder
	switch d.Kind {
	case "RecordDecl":
		if d.TagUsed != "struct" {
			return ""
		}
		fmt.Fprintf(&b, "@layout(C)\nstruct %s {\n", d.Name)
		for _, f := range d.Inner {
			t := types[f.Type.QualType]
			if f.Kind != "FieldDecl" || f.IsBitfield || !fairyBindingName(f.Name) || t == "" || strings.Contains(t, "*") || len(f.Inner) != 0 {
				return ""
			}
			fmt.Fprintf(&b, "    %s: %s\n", f.Name, t)
		}
	case "EnumDecl":
		fmt.Fprintf(&b, "enum %s {\n", d.Name)
		for _, f := range d.Inner {
			if f.Kind != "EnumConstantDecl" || !fairyBindingName(f.Name) || len(f.Inner) > 0 {
				return ""
			}
			fmt.Fprintf(&b, "    %s\n", f.Name)
		}
	case "FunctionDecl":
		ret, _, ok := strings.Cut(d.Type.QualType, "(")
		ret = strings.TrimSpace(ret)
		if !ok || d.unsupportedFunction() || strings.HasSuffix(d.Type.QualType, "()") || types[ret] == "" {
			return ""
		}
		var args []string
		for i, p := range d.Inner {
			t := types[p.Type.QualType]
			if p.Kind != "ParmVarDecl" || t == "" {
				return ""
			}
			args = append(args, fmt.Sprintf("arg%d: %s", i, t))
		}
		fmt.Fprintf(&b, "extern C %s(%s)", d.Name, strings.Join(args, ", "))
		if ret != "void" {
			fmt.Fprintf(&b, " -> %s", types[ret])
		}
		return b.String()
	default:
		return ""
	}
	return b.String() + "}"
}

// HandleImpact describes explicit responsibilities from an approved baseline.
// A changed C declaration never grants or transfers ownership by itself.
type HandleImpact struct {
	Resource string `json:"resource"`
	Factory  string `json:"factory"`
	Acquire  string `json:"acquire"`
	Output   string `json:"output"`
	Release  string `json:"release"`
	Consume  string `json:"consume"`
	Parent   string `json:"parent,omitempty"`
}

func AffectedHandles(ctx context.Context, baseline, path, target string, functions map[string]bool) ([]HandleImpact, error) {
	plan, err := loadHandlePlan(path)
	if err != nil {
		return nil, err
	}
	if _, err := renderHandlePlan(ctx, baseline, target, plan); err != nil {
		return nil, fmt.Errorf("baseline contract: %w", err)
	}
	return affectedHandles(plan, functions), nil
}

func affectedHandles(plan handlePlan, functions map[string]bool) []HandleImpact {
	result := []HandleImpact{}
	affected := map[string]bool{}
	for _, r := range plan.Resources {
		if functions[r.Acquire] || functions[r.Release] || affected[r.Parent] {
			affected[r.Type] = true
			result = append(result, HandleImpact{r.Type, r.Factory, r.Acquire, r.Output, r.Release, r.Consume, r.Parent})
		}
	}
	return result
}
