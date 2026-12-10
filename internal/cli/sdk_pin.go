package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func runSDKPin(args []string, sourceRoot string, stdout, stderr io.Writer) int {
	if len(args) != 1 || !sdkContractVersion(args[0]) {
		return invocationError(stderr, sdkContractVersionUsage("sdk-pin"))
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
	document, err := lockfile.FromWorkspace(candidate)
	if err != nil {
		return packageFailure(stderr, err)
	}
	contents, err := lockfile.Marshal(document)
	if err != nil {
		return packageFailure(stderr, err)
	}
	path := filepath.Join(candidate.Root, lockfile.FileName)
	_, current, err := lockfile.Read(path)
	if err != nil || sha256.Sum256(current) != before {
		return packageFailure(stderr, fmt.Errorf("%s changed during SDK pin preparation", lockfile.FileName))
	}
	state := "unchanged"
	if !bytes.Equal(current, contents) {
		if err := lockfile.WriteAtomic(path, contents); err != nil {
			return packageFailure(stderr, err)
		}
		state = "updated"
	}
	if _, err := fmt.Fprintf(stdout, "SDK %s: lock %s\n", args[0], state); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
