package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/target"
)

// FFIProbe compares the header's declarations without introducing a fallback
// declaration for a missing symbol. C types cannot prove ownership behavior.
func FFIProbe(module hir.Module) (string, error) {
	return ffiProbe(module, false)
}

// FFISignatureProbe also checks explicitly unchecked declarations. Callers
// must report the unchecked boundary separately from the C signature.
func FFISignatureProbe(module hir.Module) (string, error) {
	return ffiProbe(module, true)
}

func ffiProbe(module hir.Module, allowUnchecked bool) (string, error) {
	if len(module.ForeignFunctions) == 0 {
		return "", fmt.Errorf("no foreign declarations in %s", module.Path)
	}
	spec, ok := target.Lookup(target.X8664LinuxGNU)
	if !ok {
		return "", fmt.Errorf("Linux AMD64 ABI unavailable")
	}
	scalars, err := foreignScalars(spec)
	if err != nil {
		return "", err
	}
	e := emissionAnalysis{targetSpec: spec, cScalars: scalars}
	var out strings.Builder
	out.WriteString("#include \"adapter.h\"\n#include <stdint.h>\n#include <stddef.h>\n#include <sys/types.h>\n")
	seen := map[string]bool{}
	for _, fn := range module.ForeignFunctions {
		name := fn.LinkName
		if fn.ABI != "C" || !validExternalCIdentifier(name, target.X8664LinuxGNU) || seen[name] {
			return "", fmt.Errorf("%s requires a unique C symbol", fn.Name)
		}
		seen[name] = true
		ret, err := e.foreignCType(fn.ResultType, true)
		if err != nil {
			return "", fmt.Errorf("%s result: %w", name, err)
		}
		var params []string
		var types []hir.Type
		for i, p := range fn.Parameters {
			if hir.IsCCallback(p.Type) {
				return "", fmt.Errorf("%s parameter %d: callback probes are unsupported", name, i+1)
			}
			typ, err := e.foreignCType(p.Type, false)
			if err != nil {
				return "", fmt.Errorf("%s parameter %d: %w", name, i+1, err)
			}
			params = append(params, typ)
			types = append(types, p.Type)
		}
		contract, valid := hir.DecodeOwnership(fn.Ownership, types, fn.ResultType)
		if !valid || contract.Unchecked && !allowUnchecked {
			return "", fmt.Errorf("%s requires reviewed pointer ownership", name)
		}
		if len(params) == 0 {
			params = append(params, "void")
		}
		fmt.Fprintf(&out, "#ifdef %s\n#error %s is a macro\n#endif\n", name, name)
		fmt.Fprintf(&out, "_Static_assert(_Generic(&%s, %s (*)(%s): 1, default: 0), \"incompatible C declaration: %s\");\n", name, ret, strings.Join(params, ", "), name)
	}
	return out.String(), nil
}
