package cdriver

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"runtime"

	"github.com/0disoft/fairyc/internal/pecoff"
)

// BuildWindowsMSVCTargetCached reuses exact-input runtime objects, plus generated
// units for release builds, in bounded user caches. Linking always stays fresh.
func BuildWindowsMSVCTargetCached(toolchain WindowsHostToolchain, profile Profile, unitSource, runtimeSource string) (WindowsHostArtifact, error) {
	return buildWindowsObjectsCached(toolchain, profile, unitSource, runtimeSource, openRuntimeObjectStore, openUnitObjectStore, false)
}

func buildWindowsRuntimeCached(toolchain WindowsHostToolchain, profile Profile, unitSource, runtimeSource string, open runtimeStoreOpener) (WindowsHostArtifact, error) {
	return buildWindowsObjectsCached(toolchain, profile, unitSource, runtimeSource, open, nil, false)
}

func buildWindowsObjectsCached(toolchain WindowsHostToolchain, profile Profile, unitSource, runtimeSource string, open, openUnit runtimeStoreOpener, overlapRuntime bool) (WindowsHostArtifact, error) {
	return buildWindowsObjectsControlled(toolchain, profile, unitSource, runtimeSource, open, openUnit, overlapRuntime, NativeBuildControl{})
}

func buildWindowsObjectsControlled(toolchain WindowsHostToolchain, profile Profile, unitSource, runtimeSource string, open, openUnit runtimeStoreOpener, overlapRuntime bool, control NativeBuildControl) (WindowsHostArtifact, error) {
	ctx := control.context()
	timeout := buildTimeout(control.CompileTimeout, commandTimeout)
	// Development compilation is already cheap. Its measured time/space tradeoff
	// does not justify retaining generated objects or another preprocessor pass.
	if profile != OptimizedProfile {
		openUnit = nil
	}
	uncached := func(reason string) (WindowsHostArtifact, error) {
		observeNativeObject(ctx, "runtime", reason)
		observeNativeObject(ctx, "unit", reason)
		artifact, err := buildWindowsTargetControlled(toolchain, profile, unitSource, runtimeSource, &control)
		artifact.RuntimeCache = RuntimeCacheBypass
		artifact.UnitCache = RuntimeCacheBypass
		return artifact, err
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" ||
		(profile != LowProfile && profile != OptimizedProfile) || toolchain.Name != "msvc" ||
		unitSource == "" || runtimeSource == "" {
		return uncached("ineligible")
	}
	// CL/_CL_ can inject compile/link switches and additional inputs outside
	// this closed lane. Preserve their uncached behavior rather than guessing.
	effectiveEnvironment := canonicalRuntimeEnvironment(toolchain.Environment)
	if environmentValue(effectiveEnvironment, "CL") != "" || environmentValue(effectiveEnvironment, "_CL_") != "" {
		return uncached("ineligible")
	}
	compiler, err := readArtifact(toolchain.Path)
	if err != nil {
		return uncached("input_unavailable")
	}
	directory, err := os.MkdirTemp("", "fairyc-runtime-object-")
	if err != nil {
		return uncached("input_unavailable")
	}
	defer os.RemoveAll(directory)
	sourcePath := filepath.Join(directory, "runtime.c")
	if err := os.WriteFile(sourcePath, []byte(runtimeSource), 0o600); err != nil {
		return uncached("input_unavailable")
	}
	flags := msvcCompileArguments(profile, msvcC11Standard)
	var compiledUnit <-chan []byte
	if overlapRuntime && !control.explicitLimits() && profile == LowProfile && runtime.GOMAXPROCS(0) > 1 {
		compiledUnit = startWindowsDevelopmentUnit(toolchain, directory, unitSource, flags, control)
	}
	preprocessed, err := preprocessWindowsBuild(ctx, toolchain.Path, toolchain.Environment, directory, timeout,
		append(append([]string{}, flags...), "/EP", "runtime.c"))
	var unitObject []byte
	if compiledUnit != nil {
		unitObject = <-compiledUnit
	}
	if err != nil {
		if buildInterrupted(err) {
			return WindowsHostArtifact{}, buildStep("preprocess", "runtime.c", directory, err)
		}
		return uncached("snapshot_unavailable")
	}
	identity := runtimeObjectIdentity{CompilerPath: toolchain.Path, CompilerVersion: toolchain.Version,
		CompilerDigest: sha256.Sum256(compiler), Target: "x86_64-windows-msvc", Mode: C11ConsumerMode,
		Profile: profile, Flags: flags, Environment: toolchain.Environment, Source: sourceDigest(runtimeSource),
		Preprocessed: sourceDigest(preprocessed)}
	key := identity.key()
	store, _ := open()
	if store != nil {
		defer store.Close()
	}
	var artifact WindowsHostArtifact
	var snapshotWriteFailed bool
	status, err := useObservedObject(ctx, "runtime", store, key, func() ([]byte, error) {
		// Only a fresh object compile consumes the preprocessed file.
		if err := os.WriteFile(sourcePath, []byte(preprocessed), 0o600); err != nil {
			snapshotWriteFailed = true
			return nil, err
		}
		args := append(append([]string{}, flags...), "/c", "runtime.c", "/Fo:runtime.obj")
		if err := runWindowsProjectCompileCommand(ctx, toolchain.Path, toolchain.Environment, directory, maxProcessOutput, timeout, args...); err != nil {
			return nil, buildStep("compile", "runtime.c", directory, err)
		}
		return readArtifact(filepath.Join(directory, "runtime.obj"))
	}, func(object []byte) error {
		_, err := pecoff.InspectObject(object)
		return err
	}, func(object []byte) error {
		if unitObject != nil {
			var err error
			artifact, err = buildWindowsMSVCWithOptions(toolchain, profile, C11ConsumerMode, nil, WindowsMSVCBuildOptions{
				PrebuiltObjects: []WindowsHostObject{{Name: "unit.obj", Bytes: unitObject}, {Name: "runtime.obj", Bytes: object}},
				control:         &control,
			})
			if err == nil {
				artifact.UnitCache = RuntimeCacheBypass
				observeNativeObject(ctx, "unit", "ineligible")
				return nil
			}
			if buildInterrupted(err) {
				return err
			}
		}
		// Reuse the serial path to preserve CL diagnostics and fallback behavior.
		var err error
		artifact, err = buildWindowsUnitCached(toolchain, profile, unitSource, object, directory, identity, openUnit, control)
		return err
	})
	if snapshotWriteFailed {
		return uncached("snapshot_unavailable")
	}
	artifact.RuntimeCache = status
	return artifact, err
}

// This speculative object has the lifetime of the current build. The caller
// joins its compiler before starting a fallback or removing the temp directory.
func startWindowsDevelopmentUnit(toolchain WindowsHostToolchain, directory, source string, flags []string, control NativeBuildControl) <-chan []byte {
	directory = filepath.Join(directory, "unit")
	if err := os.Mkdir(directory, 0o700); err != nil {
		return nil
	}
	sourcePath := filepath.Join(directory, "unit.c")
	if err := os.WriteFile(sourcePath, []byte(source), 0o600); err != nil {
		return nil
	}
	result := make(chan []byte, 1)
	go func() {
		args := append(append([]string{}, flags...), "/c", sourcePath, "/Fo:unit.obj")
		var object []byte
		if err := runWindowsProjectCompileCommand(control.context(), toolchain.Path, toolchain.Environment, directory, maxProcessOutput, commandTimeout, args...); err == nil {
			object, _ = readArtifact(filepath.Join(directory, "unit.obj"))
		}
		result <- object
	}()
	return result
}
