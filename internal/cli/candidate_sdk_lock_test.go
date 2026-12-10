package cli

import (
	"io"
	"path/filepath"
	"slices"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func candidateSDKVectorPath() string {
	return filepath.Join("..", "sdkstdlib", "retained", "stage0.90", "optional", "std", "vec.fy")
}

// Candidate probes embed stage0.90. Build their lock and Go oracle from the
// same retained SDK when the Go compiler's default version has advanced.
func writeCandidateSDKLock(root string) error {
	workspace, err := workspaceloader.Load(root)
	if err != nil {
		return err
	}
	if sdk, ok := workspace.Package(sdkstdlib.PackagePath); ok {
		vector := slices.ContainsFunc(sdk.Sources, func(file workspaceloader.SourceFile) bool {
			return file.Path == "std/vec.fy"
		})
		const version = "0.0.0-stage0.90"
		definition, err := sdkstdlib.LoadVersion(version, vector)
		if err != nil {
			return err
		}
		workspace, err = workspaceloader.LoadWithSDKPin(root, func() (*sdkstdlib.Pin, error) {
			return &sdkstdlib.Pin{Version: version, Digest: definition.Digest}, nil
		})
		if err != nil {
			return err
		}
	}
	document, err := lockfile.FromWorkspace(workspace)
	if err != nil {
		return err
	}
	encoded, err := lockfile.Marshal(document)
	if err != nil {
		return err
	}
	return lockfile.WriteAtomic(filepath.Join(root, lockfile.FileName), encoded)
}

func prepareCandidateSDKAtlas(root string, stderr io.Writer, schema string) (preparedAtlasWorkspace, int) {
	if err := writeCandidateSDKLock(root); err != nil {
		return preparedAtlasWorkspace{}, packageFailure(stderr, err)
	}
	return prepareAtlasWorkspaceSchema(root, true, stderr, schema)
}
