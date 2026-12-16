package llvmbackend

import (
	"fmt"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"strings"
)

// Mirror the private C header spelling, accepting only directly compatible
// integer signatures. No borrowed descriptors, hidden return slots or glue.
func (m Module) PrivateHeader(p mir.Program, entry string, names []string) (string, error) {
	prefix, ok := strings.CutSuffix(entry, "main::main")
	if !ok {
		return "", fmt.Errorf("expected workspace main")
	}
	symbols := map[string]string{}
	for _, u := range m.Units {
		symbols[u.Name] = u.Symbol
	}
	types := map[hir.Type]string{hir.TypeI32: "int32_t", hir.TypeU32: "uint32_t", hir.TypeI64: "int64_t", hir.TypeUSize: "uintptr_t"}
	var b strings.Builder
	b.WriteString("#pragma once\n#include <stdint.h>\n#ifdef FY_PROJECT_PRIVATE_BINDINGS\n")
	for _, name := range names {
		full := prefix + name
		var found *mir.Function
		for i := range p.Functions {
			f := &p.Functions[i]
			if f.Name == full {
				if found != nil {
					return "", fmt.Errorf("ambiguous private function %s", name)
				}
				found = f
			}
		}
		if found == nil || symbols[full] == "" || full == entry || found.InlineBody != "" || found.DropGlueFor != (hir.Type{}) || found.ClosureTarget {
			return "", fmt.Errorf("unsupported private function %s", name)
		}
		result := types[found.ResultType]
		if found.ResultType == hir.TypeVoid {
			result = "void"
		}
		if result == "" {
			return "", fmt.Errorf("unsupported private result %s", name)
		}
		var params []string
		for _, t := range found.ParameterTypes {
			if types[t] == "" {
				return "", fmt.Errorf("unsupported private parameter %s", t)
			}
			params = append(params, types[t])
		}
		if len(params) == 0 {
			params = []string{"void"}
		}
		fmt.Fprintf(&b, "extern %s %s(%s);\n#define fy_private_fn_%x %s\n", result, symbols[full], strings.Join(params, ", "), name, symbols[full])
	}
	return b.String() + "#endif\n", nil
}
