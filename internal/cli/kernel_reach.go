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
	sdk, status := sdkIdentity(w)
	if sdk == 0 {
		return p, status
	}
	return mir.ReachableSDK(p, sdk, storage)
}
func sdkPackage(w workspaceloader.Workspace) hir.PackageID { id, _ := sdkIdentity(w); return id }
func sdkIdentity(w workspaceloader.Workspace) (hir.PackageID, string) {
	pkg, ok := w.Package(sdkstdlib.PackagePath)
	if !ok || pkg.SourceKind != workspaceloader.SourceKindSDK {
		return 0, "no-sdk"
	}
	metadata, err := w.SemanticPackages()
	if err != nil {
		return 0, "metadata-unavailable"
	}
	var sdk hir.PackageID
	for _, m := range metadata {
		if m.Path == sdkstdlib.PackagePath {
			sdk = m.ID
		}
	}
	if sdk == 0 {
		return 0, "unknown-sdk-id"
	}
	return sdk, ""
}
