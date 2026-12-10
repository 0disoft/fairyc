package cli

import (
	"encoding/json"
	"io"

	"github.com/0disoft/fairyc/internal/atlasmap"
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
	prepared, code := prepareAtlasWorkspaceSchema(sourceRoot, true, stderr, atlasmap.LogicalSchemaV3)
	if code != ExitSuccess {
		return code
	}
	report, err := atlasmap.ReviewEffects(prepared.partitions, prepared.expectations, uid, selector)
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
