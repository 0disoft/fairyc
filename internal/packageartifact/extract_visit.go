package packageartifact

import (
	"context"
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/admission"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/packagegraph"
)

// VisitAllContext extracts and verifies one independently owned package at a
// time, in package-ID order. It retains no delivered artifact. The callback
// must finish publishing or consuming each artifact before returning to bound
// residency. Earlier callbacks may have completed if a later package fails.
func VisitAllContext(ctx context.Context, program mir.Program, identities map[hir.PackageID]packagegraph.InstanceID, coordinates map[hir.PackageID]packagegraph.CoordinateID, visit func(Artifact) error) error {
	return VisitSelectedContext(ctx, program, identities, coordinates, nil, visit)
}

// VisitAllStorageTransfersContext selects the same explicit private verifier
// contract as ExtractAllStorageTransfers, without retaining a complete slice.
func VisitAllStorageTransfersContext(ctx context.Context, program mir.Program, identities map[hir.PackageID]packagegraph.InstanceID, coordinates map[hir.PackageID]packagegraph.CoordinateID, visit func(Artifact) error) error {
	return VisitSelectedStorageTransfersContext(ctx, program, identities, coordinates, nil, visit)
}

// VisitSelectedContext verifies the whole program before extracting the
// selected owner records. A nil selection visits every owner.
func VisitSelectedContext(ctx context.Context, program mir.Program, identities map[hir.PackageID]packagegraph.InstanceID, coordinates map[hir.PackageID]packagegraph.CoordinateID, selected []hir.PackageID, visit func(Artifact) error) error {
	return visitAllWithCapabilities(ctx, program, identities, coordinates, admission.Capabilities{}, selected, visit)
}

// VisitSelectedStorageTransfersContext uses the storage-transfer verifier.
func VisitSelectedStorageTransfersContext(ctx context.Context, program mir.Program, identities map[hir.PackageID]packagegraph.InstanceID, coordinates map[hir.PackageID]packagegraph.CoordinateID, selected []hir.PackageID, visit func(Artifact) error) error {
	return visitAllWithCapabilities(ctx, program, identities, coordinates, admission.Capabilities{Storage: admission.StorageTransfers}, selected, visit)
}

func visitAllWithCapabilities(ctx context.Context, program mir.Program, identities map[hir.PackageID]packagegraph.InstanceID, coordinates map[hir.PackageID]packagegraph.CoordinateID, capabilities admission.Capabilities, selected []hir.PackageID, visit func(Artifact) error) error {
	verify := func(program mir.Program) []mir.VerificationError {
		failures, _ := mir.VerifyWithCapabilitiesContext(ctx, program, capabilities)
		return failures
	}
	return visitSelected(ctx, program, identities, coordinates, verify, selected, visit)
}

func visitAll(ctx context.Context, program mir.Program, identities map[hir.PackageID]packagegraph.InstanceID, coordinates map[hir.PackageID]packagegraph.CoordinateID, verifyMIR func(mir.Program) []mir.VerificationError, visit func(Artifact) error) error {
	return visitSelected(ctx, program, identities, coordinates, verifyMIR, nil, visit)
}

func visitSelected(ctx context.Context, program mir.Program, identities map[hir.PackageID]packagegraph.InstanceID, coordinates map[hir.PackageID]packagegraph.CoordinateID, verifyMIR func(mir.Program) []mir.VerificationError, selected []hir.PackageID, visit func(Artifact) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if visit == nil {
		return fmt.Errorf("package artifact visitor is nil")
	}
	if failures := verifyMIR(program); len(failures) != 0 {
		return fmt.Errorf("verify whole program before package extraction: %w", failures[0])
	}
	packages := make(map[hir.PackageID]struct{})
	for _, function := range program.Functions {
		packages[function.Span.Package] = struct{}{}
	}
	packageIDs := make([]hir.PackageID, 0, len(packages))
	if selected == nil {
		for packageID := range packages {
			packageIDs = append(packageIDs, packageID)
		}
	} else {
		for _, id := range selected {
			if _, ok := packages[id]; !ok {
				return fmt.Errorf("missing or duplicate selected MIR owner %d", id)
			}
			delete(packages, id)
			packageIDs = append(packageIDs, id)
		}
	}
	slices.Sort(packageIDs)
	index := &extractionIndex{}
	for _, packageID := range packageIDs {
		if err := ctx.Err(); err != nil {
			return err
		}
		artifact, err := extractVerified(program, packageID, identities, coordinates, verifyMIR, index)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := visit(artifact); err != nil {
			return err
		}
	}
	return ctx.Err()
}
