package cli

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/0disoft/fairyc/internal/atlasmap"
	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/contextpack"
	"github.com/0disoft/fairyc/internal/projectmanifest"
	"github.com/0disoft/fairyc/internal/semanticsnapshot"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const (
	maxAtlasPackRecords = 65_536
	maxAtlasPackBytes   = uint64(1 << 30)
)

type atlasPackOverviewOptions struct {
	packageUID        string
	maxRecords        int
	maxSelectionBytes uint64
	maxOutputBytes    uint64
	locked            bool
	packVersion       string
}

func runAtlasPack(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	if len(arguments) == 0 {
		return invocationError(stderr, `experimental command "atlas-pack" requires a query kind`)
	}
	switch arguments[0] {
	case "overview":
		return runAtlasPackOverview(arguments[1:], sourceRoot, stdout, stderr)
	case "show", "around":
		return runAtlasPackRelations(arguments[0], arguments[1:], sourceRoot, stdout, stderr)
	default:
		return invocationError(stderr, fmt.Sprintf("experimental command \"atlas-pack\" does not support query %q", arguments[0]))
	}
}

func runAtlasPackOverview(arguments []string, sourceRoot string, stdout, stderr io.Writer) int {
	options, err := parseAtlasPackOverviewOptions(arguments)
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	prepared, code := prepareAtlasQuerySchema(sourceRoot, options.packageUID, options.locked, stderr, atlasPackSchema(options.packVersion))
	if code != ExitSuccess {
		return code
	}
	encode := contextpack.EncodeOverview
	if options.packVersion == "2" {
		encode = contextpack.EncodeOverviewV2
	} else if options.packVersion == "3" {
		encode = contextpack.EncodeOverviewV3
	}
	encoded, err := encode(prepared.index, atlasmap.QueryBudget{
		MaxRecords: options.maxRecords, MaxRelations: 0, MaxDepth: 0,
		MaxSelectionBytes: options.maxSelectionBytes,
	}, options.maxOutputBytes)
	if err != nil {
		if errors.Is(err, atlasmap.ErrQueryBudgetTooSmall) || errors.Is(err, contextpack.ErrPackTooLarge) {
			return invocationError(stderr, err.Error())
		}
		return internalError(stderr)
	}
	if _, err := stdout.Write(encoded); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func prepareAtlasQueryIndex(sourceRoot, packageUID string, locked bool, stderr io.Writer) (*atlasmap.QueryIndex, int) {
	prepared, code := prepareAtlasQuery(sourceRoot, packageUID, locked, stderr)
	return prepared.index, code
}

type preparedAtlasQuery struct {
	workspace workspaceloader.Workspace
	index     *atlasmap.QueryIndex
	snapshot  semanticsnapshot.Snapshot
}

type preparedAtlasWorkspace struct {
	compilerBuild buildidentity.Identity
	workspace     workspaceloader.Workspace
	verifiedLock  [sha256.Size]byte
	snapshot      semanticsnapshot.Snapshot
	partitions    []atlasmap.Partition
	expectations  map[string]atlasmap.LoadExpectation
}

func prepareAtlasQuery(
	sourceRoot, packageUID string,
	locked bool,
	stderr io.Writer,
) (preparedAtlasQuery, int) {
	return prepareAtlasQueryVersion(sourceRoot, packageUID, locked, stderr, false)
}

func prepareAtlasQueryVersion(sourceRoot, packageUID string, locked bool, stderr io.Writer, generic bool) (preparedAtlasQuery, int) {
	schema := atlasmap.LogicalSchema
	if generic {
		schema = atlasmap.LogicalSchemaV2
	}
	return prepareAtlasQuerySchema(sourceRoot, packageUID, locked, stderr, schema)
}

func prepareAtlasQuerySchema(sourceRoot, packageUID string, locked bool, stderr io.Writer, schema string) (preparedAtlasQuery, int) {
	prepared, code := prepareAtlasWorkspaceSchema(sourceRoot, locked, stderr, schema)
	if code != ExitSuccess {
		return preparedAtlasQuery{}, code
	}
	selected, found := selectAtlasPartition(prepared.partitions, packageUID)
	if !found {
		return preparedAtlasQuery{}, invocationError(stderr, fmt.Sprintf("workspace has no package UID %q", packageUID))
	}
	expectation, found := prepared.expectations[selected.Header().PackageInstance]
	if !found {
		return preparedAtlasQuery{}, internalError(stderr)
	}
	query := atlasmap.NewQueryIndex
	if schema == atlasmap.LogicalSchemaV2 {
		query = atlasmap.NewQueryIndexV2
	} else if schema == atlasmap.LogicalSchemaV3 {
		query = atlasmap.NewQueryIndexV3
	}
	index, err := query(selected, expectation)
	if err != nil {
		return preparedAtlasQuery{}, internalError(stderr)
	}
	return preparedAtlasQuery{workspace: prepared.workspace, index: index, snapshot: prepared.snapshot}, ExitSuccess
}

func prepareAtlasWorkspace(
	sourceRoot string,
	locked bool,
	stderr io.Writer,
) (preparedAtlasWorkspace, int) {
	return prepareAtlasWorkspaceVersion(sourceRoot, locked, stderr, false)
}

func prepareAtlasWorkspaceVersion(sourceRoot string, locked bool, stderr io.Writer, generic bool) (preparedAtlasWorkspace, int) {
	schema := atlasmap.LogicalSchema
	if generic {
		schema = atlasmap.LogicalSchemaV2
	}
	return prepareAtlasWorkspaceSchema(sourceRoot, locked, stderr, schema)
}

func prepareAtlasWorkspaceSchema(sourceRoot string, locked bool, stderr io.Writer, schema string) (preparedAtlasWorkspace, int) {
	return prepareAtlasWorkspaceWithResult(sourceRoot, locked, stderr, schema, nil)
}

func prepareAtlasWorkspaceWithResult(sourceRoot string, locked bool, stderr io.Writer, schema string, checked *compiler.Result) (preparedAtlasWorkspace, int) {
	return prepareAtlasWithImage(sourceRoot, locked, stderr, schema, checked, buildidentity.Identity{})
}

func prepareAtlasWithImage(sourceRoot string, locked bool, stderr io.Writer, schema string, checked *compiler.Result, image buildidentity.Identity) (preparedAtlasWorkspace, int) {
	if schema != atlasmap.LogicalSchema && schema != atlasmap.LogicalSchemaV2 && schema != atlasmap.LogicalSchemaV3 {
		return preparedAtlasWorkspace{}, internalError(stderr)
	}
	var verifiedLock [sha256.Size]byte
	workspace, _, err := loadWorkspaceWithLockDigest(sourceRoot, locked, &verifiedLock)
	if err != nil {
		return preparedAtlasWorkspace{}, packageFailure(stderr, err)
	}
	return prepareLoadedAtlasWithImage(context.Background(), workspace, verifiedLock, stderr, schema, checked, image)
}

func prepareLoadedAtlasWorkspace(ctx context.Context, workspace workspaceloader.Workspace, verifiedLock [sha256.Size]byte, stderr io.Writer, schema string, checked *compiler.Result) (preparedAtlasWorkspace, int) {
	return prepareLoadedAtlasWithImage(ctx, workspace, verifiedLock, stderr, schema, checked, buildidentity.Identity{})
}

func prepareLoadedAtlasWithImage(ctx context.Context, workspace workspaceloader.Workspace, verifiedLock [sha256.Size]byte, stderr io.Writer, schema string, checked *compiler.Result, compilerBuild buildidentity.Identity) (preparedAtlasWorkspace, int) {
	var err error
	var result compiler.Result
	if schema == atlasmap.LogicalSchemaV3 {
		result, err = workspacecompiler.CheckGenericContext(ctx, workspace)
	} else if schema == atlasmap.LogicalSchemaV2 {
		result, err = workspacecompiler.CheckContext(ctx, workspace)
	} else {
		input, loadErr := workspace.SemanticInput()
		if loadErr != nil {
			return preparedAtlasWorkspace{}, packageFailure(stderr, loadErr)
		}
		result, err = compiler.CheckPackagesContext(ctx, input)
	}
	if err != nil {
		return preparedAtlasWorkspace{}, internalError(stderr)
	}
	if len(result.Semantic.Diagnostics) != 0 {
		if err := writeWorkspaceDiagnostics(stderr, workspace, result.Semantic.Diagnostics); err != nil {
			return preparedAtlasWorkspace{}, ExitInternalFailure
		}
		return preparedAtlasWorkspace{}, ExitSourceDiagnostics
	}
	if len(result.Semantic.Unsupported) != 0 {
		if err := writeUnsupportedSemantics(stderr, result.Semantic.Unsupported); err != nil {
			return preparedAtlasWorkspace{}, ExitInternalFailure
		}
		return preparedAtlasWorkspace{}, ExitSourceDiagnostics
	}
	if !result.Verified {
		return preparedAtlasWorkspace{}, internalError(stderr)
	}
	if compilerBuild == (buildidentity.Identity{}) {
		compilerBuild, err = buildidentity.Current()
	}
	if err != nil {
		return preparedAtlasWorkspace{}, internalError(stderr)
	}
	prepare, current := atlasmap.PrepareWorkspace, atlasmap.CurrentWorkspaceExpectations
	if schema == atlasmap.LogicalSchemaV2 {
		prepare, current = atlasmap.PrepareWorkspaceV2, atlasmap.CurrentWorkspaceExpectationsV2
	} else if schema == atlasmap.LogicalSchemaV3 {
		prepare, current = atlasmap.PrepareWorkspaceV3, atlasmap.CurrentWorkspaceExpectationsV3
	}
	snapshot, partitions, err := prepare(workspace, result, compilerBuild)
	if err != nil {
		return preparedAtlasWorkspace{}, internalError(stderr)
	}
	expectations, err := current(workspace, result, compilerBuild)
	if err != nil {
		return preparedAtlasWorkspace{}, internalError(stderr)
	}
	if checked != nil {
		*checked = result
	}
	return preparedAtlasWorkspace{
		compilerBuild: compilerBuild, workspace: workspace, verifiedLock: verifiedLock, snapshot: snapshot, partitions: partitions, expectations: expectations,
	}, ExitSuccess
}

func selectAtlasPartition(partitions []atlasmap.Partition, packageUID string) (atlasmap.Partition, bool) {
	for _, partition := range partitions {
		if partition.Header().PackageUID == packageUID {
			return partition, true
		}
	}
	return atlasmap.Partition{}, false
}

func parseAtlasPackOverviewOptions(arguments []string) (atlasPackOverviewOptions, error) {
	options := atlasPackOverviewOptions{}
	_, err := parseCommandFlags(arguments, flagSchema{Command: "atlas-pack overview", Experimental: true, Flags: []flagDefinition{
		{Name: "--pack-version", Kind: flagScalar},
		{Name: "--package-uid", Kind: flagScalar},
		{Name: "--max-records", Kind: flagScalar},
		{Name: "--max-selection-bytes", Kind: flagScalar},
		{Name: "--max-output-bytes", Kind: flagScalar},
		{Name: "--locked", Kind: flagSwitch},
	}, Required: []string{"--package-uid", "--max-records", "--max-selection-bytes", "--max-output-bytes"}}, func(flag, value string) error {
		switch flag {
		case "--locked":
			options.locked = true
		case "--pack-version":
			if value != "1" && value != "2" && value != "3" {
				return fmt.Errorf("experimental command \"atlas-pack overview\" requires --pack-version as 1, 2 or 3")
			}
			options.packVersion = value
		case "--package-uid":
			if err := validateAtlasPackageUID("atlas-pack overview", value); err != nil {
				return err
			}
			options.packageUID = value
		case "--max-records":
			parsed, err := parseAtlasPositiveLimit("atlas-pack overview", flag, value, maxAtlasPackRecords)
			if err != nil {
				return err
			}
			options.maxRecords = int(parsed)
		case "--max-selection-bytes":
			parsed, err := parseAtlasPositiveLimit("atlas-pack overview", flag, value, maxAtlasPackBytes)
			if err != nil {
				return err
			}
			options.maxSelectionBytes = parsed
		case "--max-output-bytes":
			parsed, err := parseAtlasPositiveLimit("atlas-pack overview", flag, value, maxAtlasPackBytes)
			if err != nil {
				return err
			}
			options.maxOutputBytes = parsed
		}
		return nil
	})
	if err != nil {
		return atlasPackOverviewOptions{}, err
	}

	return options, nil
}

func parseAtlasPositiveLimit(command, flag, value string, maximum uint64) (uint64, error) {
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil || parsed == 0 || parsed > maximum || value != strconv.FormatUint(parsed, 10) {
		return 0, fmt.Errorf("experimental command %q requires %s as a canonical decimal from 1 through %d", command, flag, maximum)
	}
	return parsed, nil
}

func parseAtlasNonnegativeLimit(command, flag, value string, maximum uint64) (uint64, error) {
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil || parsed > maximum || value != strconv.FormatUint(parsed, 10) {
		return 0, fmt.Errorf("experimental command %q requires %s as a canonical decimal from 0 through %d", command, flag, maximum)
	}
	return parsed, nil
}

func validateAtlasPackageUID(command, value string) error {
	if len(value) > 256 || !projectmanifest.ValidPackageUID(value) {
		return fmt.Errorf("experimental command %q requires --package-uid as at most 256 bytes in manifest-v1 lowercase dotted form", command)
	}
	return nil
}
