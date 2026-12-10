package cdriver

import (
	"context"
	"os"
	"path/filepath"
)

// Small units keep the original combined compile/link. Only the system GCC
// lane has local benchmark evidence to justify another preprocessing pass.
const minCachedLinuxUnitBytes = 128 << 10

func linkLinuxReleaseUnit(ctx context.Context, toolchain Toolchain, directory, source string,
	identity runtimeObjectIdentity, flags []string, open runtimeStoreOpener,
) (handled bool, err error) {
	if open == nil || identity.Profile != OptimizedProfile || len(source) < minCachedLinuxUnitBytes ||
		!systemGCCSnapshot(toolchain, identity.Environment) {
		observeNativeObject(ctx, "unit", "ineligible")
		return false, nil
	}
	store, _ := open()
	if store == nil {
		observeNativeObject(ctx, "unit", "store_unavailable")
		return false, nil
	}
	defer store.Close()
	preprocessCtx, cancel := context.WithTimeout(ctx, commandTimeout)
	snapshot, err := preprocessRuntimeContext(preprocessCtx, toolchain.Path, identity.Environment, directory,
		append(append([]string{}, flags...), "-E", "unit.c"))
	cancel()
	if err != nil {
		if buildInterrupted(err) {
			return true, buildStep("preprocess", "unit.c", directory, err)
		}
		observeNativeObject(ctx, "unit", "snapshot_unavailable")
		return false, nil
	}
	identity.Source = sourceDigest(source)
	identity.Preprocessed = sourceDigest(snapshot)
	snapshotPath := filepath.Join(directory, "unit.i")
	objectPath := filepath.Join(directory, "unit.o")
	var snapshotWriteFailed bool
	_, err = useObservedObject(ctx, "unit", store, identity.unitKey(), func() ([]byte, error) {
		if err := os.WriteFile(snapshotPath, []byte(snapshot), 0o600); err != nil {
			snapshotWriteFailed = true
			return nil, err
		}
		args := append(append([]string{}, identity.Flags...), "-c", snapshotPath, "-o", objectPath)
		if err := runNativeGNUCommand(ctx, "compile", commandTimeout, toolchain.Path, args...); err != nil {
			return nil, buildStep("compile", "unit.c", directory, err)
		}
		return readArtifact(objectPath)
	}, validateLinuxRuntimeObject, func(object []byte) error {
		if err := os.WriteFile(objectPath, object, 0o600); err != nil {
			return err
		}
		return buildStep("link", "executable", directory, runNativeGNUCommand(ctx, "link", commandTimeout, toolchain.Path,
			objectPath, filepath.Join(directory, "runtime.o"), "-o", filepath.Join(directory, "program")))
	})
	if snapshotWriteFailed {
		observeNativeObject(ctx, "unit", "snapshot_unavailable")
		return false, nil
	}
	return true, err
}
