package cli

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

// Keep all user functions, indirect targets and reachable resource drops.
// Fail closed to the original verified module if projection loses any invariant.
func reachableSDK(p mir.Program, w workspaceloader.Workspace, storage bool) (mir.Program, string) {
	pkg, ok := w.Package(sdkstdlib.PackagePath)
	if !ok || pkg.SourceKind != workspaceloader.SourceKindSDK {
		return p, "no-sdk"
	}
	metadata, err := w.SemanticPackages()
	if err != nil {
		return p, "metadata-unavailable"
	}
	var sdk hir.PackageID
	for _, m := range metadata {
		if m.Path == sdkstdlib.PackagePath {
			sdk = m.ID
		}
	}
	if sdk == 0 {
		return p, "unknown-sdk-id"
	}
	return mir.ReachableSDK(p, sdk, storage)
}
