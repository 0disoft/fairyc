package cdriver

import (
	"context"
	"os"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/target"
)

// Only the system GCC lane has local benchmark evidence to justify another
// preprocessing pass for large units.
const minCachedLinuxUnitBytes = 128 << 10

func linuxReleaseUnitCacheEligible(toolchain Toolchain, profile Profile, source string, environment []string) bool {
	return toolchain.Target == target.X8664LinuxGNU && profile == OptimizedProfile &&
		len(source) >= minCachedLinuxUnitBytes && systemGCCSnapshot(toolchain, environment)
}

func linkLinuxReleaseUnit(ctx context.Context, directory, source string,
	identity runtimeObjectIdentity, open runtimeStoreOpener, compile func(...string) error, link func() error,
) (handled bool, err error) {
	store, _ := open()
	if store == nil {
		observeNativeObject(ctx, "unit", "store_unavailable")
		return false, nil
	}
	defer store.Close()
	args := append(compilerArguments(identity.Profile, nil), "-E", "unit.c")
	snapshot, err := preprocessRuntimeContext(ctx, identity.CompilerPath, identity.Environment, directory, args)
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
		if err := compile(args...); err != nil {
			return nil, buildStep("compile", "unit.c", directory, err)
		}
		return readArtifact(objectPath)
	}, validateLinuxRuntimeObject, func(object []byte) error {
		if err := os.WriteFile(objectPath, object, 0o600); err != nil {
			return err
		}
		return link()
	})
	if snapshotWriteFailed {
		observeNativeObject(ctx, "unit", "snapshot_unavailable")
		return false, nil
	}
	return true, err
}
