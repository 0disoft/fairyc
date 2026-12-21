package sdkstdlib

import (
	_ "embed"
	"fmt"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/target"
)

//go:embed ilp32/namefirst/num.fy
var nameFirstNum32 []byte

//go:embed ilp32/sources/num.fy
var legacyNum32 []byte

func num32(version string) ([]byte, error) {
	switch version {
	case NameFirstVersion:
		return nameFirstNum32, nil
	case Version:
		return legacyNum32, nil
	default:
		return nil, fmt.Errorf("no wasm32 std::num for SDK %s", version)
	}
}

// WasmNum selects the embedded ILP32 implementation before semantic checking.
// The workspace and its lock continue to describe the original SDK distribution.
func WasmNum(version string) (*ast.Module, error) {
	if target.USize(target.Wasm32Emscripten).Bits != 32 {
		return nil, fmt.Errorf("wasm32 SDK requires 32-bit usize")
	}
	data, err := num32(version)
	if err != nil {
		return nil, err
	}
	a, err := frontend.AnalyzeSyntax(source.NewFile("std/num.fy", data), source.DefaultLimits())
	if err != nil || a.AST == nil || a.AST.Path != "std::num" {
		return nil, fmt.Errorf("invalid wasm32 std::num for SDK %s", version)
	}
	a.AST.TargetID = string(target.Wasm32Emscripten)
	return a.AST, nil
}

// CompilationInstance distinguishes target-specific SDK sources in artifact
// keys without changing the package graph identity used for source resolution.
func CompilationInstance(base packagegraph.InstanceID, version string, id target.ID) (packagegraph.InstanceID, error) {
	if id != target.Wasm32Emscripten {
		return base, nil
	}
	data, err := num32(version)
	if err != nil {
		return packagegraph.InstanceID{}, err
	}
	return packagegraph.ComputeInstanceID(packagegraph.Identity{
		PackageUID: PackageUID, VersionIdentity: version,
		SourceIdentity: "fairyc.wasm32-sdk/v1;" + base.String() + ";" + SourceHash(data),
	})
}
