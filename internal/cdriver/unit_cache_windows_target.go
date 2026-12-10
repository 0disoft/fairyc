package cdriver

import (
	"os"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/pecoff"
)

func buildWindowsUnitCached(toolchain WindowsHostToolchain, profile Profile, source string,
	runtimeObject []byte, directory string, identity runtimeObjectIdentity, open runtimeStoreOpener, control NativeBuildControl,
) (WindowsHostArtifact, error) {
	ctx := control.context()
	timeout := buildTimeout(control.CompileTimeout, commandTimeout)
	runtimeInput := WindowsHostObject{Name: "runtime.obj", Bytes: runtimeObject}
	uncached := func() (WindowsHostArtifact, error) {
		artifact, err := buildWindowsMSVCWithOptions(toolchain, profile, C11ConsumerMode,
			[]windowsMSVCSource{{Name: "unit.c", Contents: source}},
			WindowsMSVCBuildOptions{PrebuiltObjects: []WindowsHostObject{runtimeInput}, control: &control})
		artifact.UnitCache = RuntimeCacheBypass
		return artifact, err
	}
	if open == nil {
		return uncached()
	}
	store, _ := open()
	if store == nil {
		return uncached()
	}
	defer store.Close()
	path := filepath.Join(directory, "unit.c")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		return uncached()
	}
	flags := identity.Flags
	snapshot, err := preprocessWindowsBuild(ctx, toolchain.Path, toolchain.Environment, directory, timeout,
		append(append([]string{}, flags...), "/EP", "unit.c"))
	if err != nil {
		if buildInterrupted(err) {
			return WindowsHostArtifact{}, buildStep("preprocess", "unit.c", directory, err)
		}
		return uncached()
	}
	identity.Source = sourceDigest(source)
	identity.Preprocessed = sourceDigest(snapshot)
	var artifact WindowsHostArtifact
	var snapshotWriteFailed bool
	status, err := useRuntimeObject(store, identity.unitKey(), func() ([]byte, error) {
		if err := os.WriteFile(path, []byte(snapshot), 0o600); err != nil {
			snapshotWriteFailed = true
			return nil, err
		}
		args := append(append([]string{}, flags...), "/c", "unit.c", "/Fo:unit.obj")
		if err := runWindowsProjectCompileCommand(ctx, toolchain.Path, toolchain.Environment, directory, maxProcessOutput, timeout, args...); err != nil {
			return nil, buildStep("compile", "unit.c", directory, err)
		}
		return readArtifact(filepath.Join(directory, "unit.obj"))
	}, func(object []byte) error {
		_, err := pecoff.InspectObject(object)
		return err
	}, func(object []byte) error {
		var err error
		artifact, err = buildWindowsMSVCWithOptions(toolchain, profile, C11ConsumerMode, nil,
			WindowsMSVCBuildOptions{control: &control, PrebuiltObjects: []WindowsHostObject{
				{Name: "unit.obj", Bytes: object}, runtimeInput,
			}})
		return err
	})
	if snapshotWriteFailed {
		return uncached()
	}
	artifact.UnitCache = status
	return artifact, err
}
