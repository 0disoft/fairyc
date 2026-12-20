package workspacecompiler

import (
	"context"
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func selectTarget(input semantic.PackageInput, id target.ID) (semantic.PackageInput, error) {
	if policy := target.Operations(id, target.Host{}); !policy.Check && policy.Reason != "" {
		return semantic.PackageInput{}, fmt.Errorf("target %q: %s", id, policy.Reason)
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
				spec, ok = target.LookupForCheck(id)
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
