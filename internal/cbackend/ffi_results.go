package cbackend

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

type handleDeclaration struct {
	link   string
	types  []string
	modes  hir.OwnershipContract
	output int
}

// Reconstruct both status edges from the same slot model used by the
// compiler. A missing failure edge must never default to consumption.
func checkedHandle(c hir.BoundaryContract, id target.ID) (handleDeclaration, mir.ForeignFunction, error) {
	d := handleDeclaration{link: c.Link, output: -1}
	f := mir.ForeignFunction{Name: c.Symbol, LinkName: c.Link, ABI: "C", ResultType: hir.TypeI32}
	invalid := fmt.Errorf("expected a complete i32 opaque handle contract for %q", c.Link)
	if c.Source != "declaration" || c.Reason != "" || c.Result != "i32" || !validExternalCIdentifier(c.Link, id) || c.Symbol == "" || len(c.Parameters) == 0 {
		return d, f, invalid
	}
	switch c.Link {
	case "int32_t", "NULL", "abort", "fy_result", "fy_input", "fy_handle":
		return d, f, invalid
	}
	handle := hir.RawPointer(hir.TypeVoid, true)
	d.modes.Slots = make([]hir.OwnershipMode, len(c.Parameters)+1)
	for _, p := range c.Parameters {
		var typ hir.Type
		var name string
		switch p {
		case "i32":
			typ, name = hir.TypeI32, "int32_t"
		case "*mut void":
			typ, name = handle, "void *"
		case "*mut i32":
			typ, name = hir.RawPointer(hir.TypeI32, true), "int32_t *"
		case "*mut *mut void":
			typ, name = hir.RawPointer(handle, true), "void **"
		default:
			return d, f, invalid
		}
		d.types = append(d.types, name)
		f.ParameterTypes = append(f.ParameterTypes, typ)
	}
	for _, r := range c.Rules {
		if r.Slot < 0 || r.Slot >= len(c.Parameters) {
			return d, f, invalid
		}
		if r.Condition == "status-nonzero" {
			continue
		}
		var mode hir.OwnershipMode
		switch r.Obligation {
		case "borrow":
			mode = hir.Borrow
		case "consume":
			if len(c.Parameters) != 1 || f.ParameterTypes[0] != handle {
				return d, f, invalid
			}
			mode = hir.Consume
			if r.Condition == "status-zero" {
				mode = hir.ConsumeSuccess
			}
		case "out_owned":
			if d.output >= 0 || r.Release == "" || f.ParameterTypes[r.Slot] != hir.RawPointer(handle, true) {
				return d, f, invalid
			}
			d.output = r.Slot
			d.modes.Release = r.Release
			mode = hir.OutOwned
			if r.Condition == "status-zero" {
				mode = hir.OutOwnedSuccess
			}
		default:
			return d, f, invalid
		}
		d.modes.Slots[r.Slot] = mode
	}
	if !d.modes.Valid(f.ParameterTypes, f.ResultType) || !slices.Equal(c.Rules, hir.BoundaryRules(d.modes, d.modes.Release)) {
		return d, f, invalid
	}
	f.Ownership = d.modes.Encode()
	return d, f, nil
}

// HandleResultHeader only emits paired status-returning acquisitions. No
// source text or arbitrary C spelling from a saved review is interpolated.
func HandleResultHeader(e *hir.BoundaryEvidence) (string, error) {
	if e == nil {
		return "", fmt.Errorf("result wrappers require language 23 ownership evidence")
	}
	id := target.ID(e.Target)
	if _, ok := target.LookupForC(id); !ok {
		return "", fmt.Errorf("unknown ownership review target %q", id)
	}
	declarations := map[string]handleDeclaration{}
	var factories []string
	var program mir.Program
	names := map[string]bool{}
	for i, c := range e.Contracts {
		if names[c.Link] || names["symbol:"+c.Symbol] {
			return "", fmt.Errorf("duplicate C contract %q", c.Link)
		}
		names[c.Link], names["symbol:"+c.Symbol] = true, true
		if !slices.ContainsFunc(c.Rules, func(r hir.BoundaryRule) bool {
			return r.Obligation == "out_owned" || r.Obligation == "consume" || r.Obligation == "owned"
		}) {
			continue
		}
		d, f, err := checkedHandle(c, id)
		if err != nil {
			return "", err
		}
		f.Symbol = hir.SymbolID(i + 1)
		program.ForeignFunctions = append(program.ForeignFunctions, f)
		declarations[d.link] = d
		if d.output >= 0 {
			factories = append(factories, d.link)
		}
	}
	if len(factories) == 0 {
		return "", fmt.Errorf("no status-returning owned output contracts")
	}
	if failures := mir.Verify(program); len(failures) != 0 {
		return "", failures[0]
	}
	slices.Sort(factories)
	var body strings.Builder
	for _, name := range factories {
		d := declarations[name]
		release, ok := declarations[d.modes.Release]
		if !ok || !release.modes.Slots[0].Consumes() {
			return "", fmt.Errorf("no release policy for %s", name)
		}
		for _, prefix := range []string{"fairyc_owner_", "fairyc_result_", "fairyc_acquire_", "fairyc_release_"} {
			if names[prefix+name] {
				return "", fmt.Errorf("wrapper name collision for %s", name)
			}
		}
		d.emit(&body, release)
	}
	guard := fmt.Sprintf("FAIRYC_RESULTS_%X_H", sha256.Sum256([]byte(body.String())))
	return fmt.Sprintf("/* Generated C11. Move owners, never copy them. */\n#ifndef %s\n#define %s\n#include <stdint.h>\n#include <stdlib.h>\n%s#endif\n", guard, guard, body.String()), nil
}

func (d handleDeclaration) emit(out *strings.Builder, release handleDeclaration) {
	var params, args []string
	for i, t := range d.types {
		if i == d.output {
			args = append(args, "&fy_result.owner.handle")
			continue
		}
		arg := fmt.Sprintf("p%d", i)
		if arg == d.link {
			arg += "_arg"
		}
		params = append(params, t+" "+arg)
		args = append(args, arg)
	}
	if len(params) == 0 {
		params = []string{"void"}
	}
	n := d.link
	fmt.Fprintf(out, "\nextern int32_t %s(%s);\nextern int32_t %s(void *);\n", n, strings.Join(d.types, ", "), release.link)
	fmt.Fprintf(out, "typedef struct { void *handle; } fairyc_owner_%s;\ntypedef struct { int32_t status; fairyc_owner_%s owner; } fairyc_result_%s;\n", n, n, n)
	fmt.Fprintf(out, "static inline fairyc_result_%s fairyc_acquire_%s(%s) {\n    fairyc_result_%s fy_result = {0};\n    fy_result.status = %s(%s);\n", n, n, strings.Join(params, ", "), n, n, strings.Join(args, ", "))
	if d.modes.Slots[d.output].OnSuccess() {
		out.WriteString("    if (fy_result.status != 0 && fy_result.owner.handle) abort();\n")
	}
	out.WriteString("    return fy_result;\n}\n")
	fmt.Fprintf(out, "static inline fairyc_result_%s fairyc_release_%s(fairyc_owner_%s *fy_input) {\n    if (!fy_input || !fy_input->handle) abort();\n    fairyc_result_%s fy_result = {0};\n    void *fy_handle = fy_input->handle;\n    fy_input->handle = NULL;\n    fy_result.status = %s(fy_handle);\n", n, n, n, n, release.link)
	if release.modes.Slots[0].OnSuccess() {
		out.WriteString("    if (fy_result.status != 0) fy_result.owner.handle = fy_handle;\n")
	}
	out.WriteString("    return fy_result;\n}\n")
}
