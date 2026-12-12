package cli

import (
	"crypto/sha256"
	"fmt"
	"io"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func runSDKPin(args []string, sourceRoot string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] != sdkstdlib.Version {
		return invocationError(stderr, "language 21 requires SDK "+sdkstdlib.Version+"; inspect historical bundles with sdk-contract")
	}
	var before [sha256.Size]byte
	workspace, _, err := loadWorkspaceWithLockDigest(sourceRoot, true, &before)
	if err != nil {
		if code, handled := stableWorkspaceLoadFailure(stderr, err); handled {
			return code
		}
		return packageFailure(stderr, err)
	}
	candidate, err := workspaceloader.WithSDKVersion(workspace, args[0])
	if err != nil {
		return packageFailure(stderr, err)
	}
	if code := checkLoadedWorkspace(candidate, "", workspaceCheckOptions{stable: true}, io.Discard, stderr); code != ExitSuccess {
		return code
	}
	// Language 21 accepts only the current SDK. Re-pinning must keep
	// any host profiles recorded by an explicit native lock.
	_, data, err := lockfile.Read(filepath.Join(candidate.Root, lockfile.FileName))
	if err != nil || sha256.Sum256(data) != before {
		return packageFailure(stderr, fmt.Errorf("lock changed during SDK verification"))
	}
	if _, err := fmt.Fprintf(stdout, "SDK %s: lock unchanged\n", args[0]); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
