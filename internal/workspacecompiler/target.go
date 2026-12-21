package workspacecompiler

import (
	"context"
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func selectTarget(input semantic.PackageInput, id target.ID) (semantic.PackageInput, error) {
	if policy := target.Operations(id, target.Host{}); !policy.Check && policy.Reason != "" {
		return semantic.PackageInput{}, fmt.Errorf("target %q: %s", id, policy.Reason)
	}
	return applyTarget(input, id)
}

func applyTarget(input semantic.PackageInput, id target.ID) (semantic.PackageInput, error) {
	if id == target.Wasm32Emscripten {
		var err error
		for _, f := range input.Files {
			if !f.BundledSDK && (!f.StrictOwnership || !f.Module.V2) {
				return semantic.PackageInput{}, &workspaceloader.LoadError{Path: f.Path, Reason: "browser target", Detail: "wasm32 source checks require language 23"}
			}
		}
		input, err = workspaceloader.SelectBrowserSDK(input, sdkstdlib.NameFirstVersion)
		if err != nil {
			return semantic.PackageInput{}, err
		}
	}
	var spec target.Spec
	for i, file := range input.Files {
		if !file.Module.V2 || file.Module.TargetID == string(id) {
			continue
		}
		if spec.ID == "" {
			var ok bool
			if id == target.RISCV64NoneELF {
				spec, ok = target.Lookup(target.RISCV64LinuxGNU)
				spec.ID, spec.OperatingSystem, spec.Environment = id, "none", "elf"
			} else {
				spec, ok = target.Lookup(id)
			}
			if !ok {
				return semantic.PackageInput{}, fmt.Errorf("unknown selection target %q", id)
			}
			input.Files = slices.Clone(input.Files)
		}
		if file.Module.TargetSyntax == nil {
			copy := *file.Module
			copy.TargetID = string(id)
			input.Files[i].Module = &copy
			continue
		}
		m, err := ast.LowerForTarget(file.Module.TargetSyntax, spec)
		if err != nil {
			return semantic.PackageInput{}, err
		}
		input.Files[i].Module = m
	}
	return input, nil
}

func CheckForTarget(workspace workspaceloader.Workspace, id target.ID) (compiler.Result, error) {
	input, err := workspace.SemanticInput()
	if err != nil {
		return compiler.Result{}, err
	}
	input, err = selectTarget(input, id)
	if err != nil {
		return compiler.Result{}, err
	}
	return checkContext(context.Background(), workspace, &input, false)
}

// BrowserRecords admits only declarations for layout inspection. Do not
// expose executable MIR while target-width integer checking is unavailable.
func BrowserRecords(workspace workspaceloader.Workspace) ([]mir.StructType, error) {
	input, err := workspace.SemanticInput()
	if err != nil {
		return nil, err
	}
	input, err = applyTarget(input, target.Wasm32Emscripten)
	if err != nil {
		return nil, err
	}
	for _, file := range input.Files {
		m := file.Module
		if !file.StrictOwnership || m.TargetID != string(target.Wasm32Emscripten) || len(m.Functions)+len(m.ForeignFunctions)+len(m.Enums)+len(m.Resources)+len(m.States)+len(m.Constants)+len(m.StaticAssertions) != 0 {
			return nil, fmt.Errorf("browser layout requires a language 23 record-only workspace (%s)", file.Path)
		}
	}
	checked, err := checkContext(context.Background(), workspace, &input, false)
	if err != nil {
		return nil, err
	}
	if !checked.Verified {
		return nil, fmt.Errorf("browser record validation failed: %v %v", checked.Semantic.Diagnostics, checked.Semantic.Unsupported)
	}
	return checked.MIR.StructTypes, nil
}

// Cached bodies are assembled into a fresh program. Bind the current
// target after reassembly and check every retained immediate before reuse.
func bindBrowserWidth(result *Result, err *error) {
	if *err != nil || !result.Compiler.Verified {
		return
	}
	p := &result.Compiler.MIR
	p.USizeBits = target.USize(target.Wasm32Emscripten).Bits
	if !p.ValidUSizeOperands() {
		*result = Result{}
		*err = fmt.Errorf("cached MIR exceeds wasm32 usize range")
	}
}
