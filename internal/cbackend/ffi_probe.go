package cbackend

import (
	"fmt"
	"runtime"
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
	signatures, err := ffiSignatures(module, allowUnchecked)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	out.WriteString("#include \"adapter.h\"\n#include <stdint.h>\n#include <stddef.h>\n#include <sys/types.h>\n")
	for i, signature := range signatures {
		name := module.ForeignFunctions[i].LinkName
		fmt.Fprintf(&out, "#ifdef %s\n#error %s is a macro\n#endif\n", name, name)
		fmt.Fprintf(&out, "_Static_assert(_Generic(&%s, %s: 1, default: 0), \"incompatible C declaration: %s\");\n", name, signature, name)
	}
	return out.String(), nil
}

// FFISignatures returns the C pointer types used by header probes in declaration order.
func FFISignatures(module hir.Module) ([]string, error) { return ffiSignatures(module, true) }

func ffiSignatures(module hir.Module, allowUnchecked bool) ([]string, error) {
	var signatures []string
	if len(module.ForeignFunctions) == 0 {
		return nil, fmt.Errorf("no foreign declarations in %s", module.Path)
	}
	id := target.X8664LinuxGNU
	if runtime.GOOS == "windows" {
		id = target.X8664WindowsMSVC
	}
	spec, ok := target.Lookup(id)
	if !ok {
		return nil, fmt.Errorf("%s ABI unavailable", id)
	}
	scalars, err := foreignScalars(spec)
	if err != nil {
		return nil, err
	}
	e := emissionAnalysis{targetSpec: spec, cScalars: scalars}
	seen := map[string]bool{}
	for _, fn := range module.ForeignFunctions {
		name := fn.LinkName
		if fn.ABI != "C" || !validExternalCIdentifier(name, id) || seen[name] {
			return nil, fmt.Errorf("%s requires a unique C symbol", fn.Name)
		}
		seen[name] = true
		ret, err := e.foreignCType(fn.ResultType, true)
		if err != nil {
			return nil, fmt.Errorf("%s result: %w", name, err)
		}
		var params []string
		var types []hir.Type
		for i, p := range fn.Parameters {
			if hir.IsCCallback(p.Type) {
				return nil, fmt.Errorf("%s parameter %d: callback probes are unsupported", name, i+1)
			}
			typ, err := e.foreignCType(p.Type, false)
			if err != nil {
				return nil, fmt.Errorf("%s parameter %d: %w", name, i+1, err)
			}
			params = append(params, typ)
			types = append(types, p.Type)
		}
		contract, valid := hir.DecodeOwnership(fn.Ownership, types, fn.ResultType)
		if !valid || contract.Unchecked && !allowUnchecked {
			return nil, fmt.Errorf("%s requires reviewed pointer ownership", name)
		}
		if len(params) == 0 {
			params = append(params, "void")
		}
		signatures = append(signatures, fmt.Sprintf("%s (*)(%s)", ret, strings.Join(params, ", ")))
	}
	return signatures, nil
}
