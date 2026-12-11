package cli

import (
	"encoding/json"
	"io"

	"github.com/0disoft/fairyc/internal/atlasmap"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
)

func runAtlasEffects(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	const command = "atlas-effects"
	var uid, selector string
	_, err := parseCommandFlags(arguments, flagSchema{
		Command: command, Experimental: true,
		Flags:    []flagDefinition{{Name: "--package-uid", Kind: flagScalar}, {Name: "--symbol", Kind: flagScalar}},
		Required: []string{"--package-uid"},
	}, func(flag, value string) error {
		if flag == "--package-uid" {
			uid = value
			return validateAtlasPackageUID(command, value)
		}
		selector = value
		return atlasmap.ValidateImpactSelector(value)
	})
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	var checked compiler.Result
	prepared, code := prepareAtlasWorkspaceWithResult(sourceRoot, true, stderr, atlasmap.LogicalSchemaV3, &checked)
	if code != ExitSuccess {
		return code
	}
	report, err := prepared.effects(checked, uid, selector)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	data, err := json.Marshal(report)
	if err != nil {
		return internalError(stderr)
	}
	if len(data) > 4<<20 {
		return invocationError(stderr, "effect review output exceeds 4 MiB")
	}
	if _, err := stdout.Write(data); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func (prepared preparedAtlasWorkspace) effects(checked compiler.Result, uid, selector string) (atlasmap.EffectReview, error) {
	instances, err := prepared.workspace.PackageIdentities()
	if err != nil {
		return atlasmap.EffectReview{}, err
	}
	ids := make(map[string]hir.PackageID, len(instances))
	for id, instance := range instances {
		ids[instance.String()] = id
	}
	return atlasmap.ReviewCheckedEffects(prepared.partitions, prepared.expectations, uid, selector, checked, ids)
}
