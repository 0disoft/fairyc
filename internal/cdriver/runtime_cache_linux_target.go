package cdriver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// BuildCached reuses only the runtime object; validation/instrumentation APIs
// remain uncached. The generated unit and final executable are always rebuilt.
func BuildCached(toolchain Toolchain, profile Profile, unitSource, runtimeSource string) (Artifact, error) {
	return buildLinuxRuntimeCached(toolchain, profile, unitSource, runtimeSource, openRuntimeObjectStore)
}

func buildLinuxRuntimeCached(toolchain Toolchain, profile Profile, unitSource, runtimeSource string, open runtimeStoreOpener) (Artifact, error) {
	return buildLinuxRuntimeCachedControlled(toolchain, profile, unitSource, runtimeSource, open, nil, NativeBuildControl{})
}

func buildLinuxRuntimeCachedControlled(toolchain Toolchain, profile Profile, unitSource, runtimeSource string,
	open, openUnit runtimeStoreOpener, control NativeBuildControl,
) (Artifact, error) {
	if profile != LowProfile && profile != OptimizedProfile {
		return Artifact{}, fmt.Errorf("unsupported C profile")
	}
	ctx := control.context()
	uncached := func(reason string) (Artifact, error) {
		observeNativeObject(ctx, "runtime", reason)
		artifact, err := buildWithControl(toolchain, profile, nil, unitSource, runtimeSource, control)
		artifact.RuntimeCache = RuntimeCacheBypass
		return artifact, err
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" ||
		toolchain.Target != "x86_64-linux-gnu" ||
		(toolchain.Name != "gcc" && toolchain.Name != "clang") || unitSource == "" || runtimeSource == "" {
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
	flags := compilerArguments(profile, nil)
	environment := append(os.Environ(), "LC_ALL=C", "LANG=C")
	// Retain line/system-header markers so strict C warnings still distinguish
	// libc headers from project-owned input when compiling the snapshot.
	preprocessCtx, finishPreprocess := context.WithTimeout(ctx, commandTimeout)
	args := append(append([]string{}, flags...), "-E", "runtime.c")
	final := control.Final
	if final != nil && (profile != LowProfile || toolchain.Path != final.gcc || strings.ContainsAny(directory, ", \\\n\t")) {
		final = nil
	}
	var probeDone chan struct{}
	if final != nil {
		probeDone = make(chan struct{})
		go func(recorder *FinalBuild) { defer close(probeDone); recorder.probe(ctx) }(final)
		defer func() { <-probeDone }()
		args = append(args, "-v", "-MD", "-MT", "fairy", "-MF", "runtime.d")
	}
	preprocessed, verbose, err := capturePreprocessing(preprocessCtx, toolchain.Path, environment, directory, args)
	finishPreprocess()
	if err != nil {
		if buildInterrupted(err) {
			return Artifact{}, buildStep("preprocess", "runtime.c", directory, err)
		}
		return uncached("snapshot_unavailable")
	}
	identity := linuxSnapshotObjectIdentity(toolchain, profile, compiler, flags, environment)
	identity.Source = sourceDigest(runtimeSource)
	identity.Preprocessed = sourceDigest(preprocessed)
	store, _ := open()
	if store != nil {
		defer store.Close()
	}
	unitPath, objectPath, executablePath := filepath.Join(directory, "unit.c"), filepath.Join(directory, "runtime.o"), filepath.Join(directory, "program")
	if err := os.WriteFile(unitPath, []byte(unitSource), 0o600); err != nil {
		return Artifact{}, err
	}
	var contents []byte
	var snapshotWriteFailed bool
	status, err := useObservedObject(ctx, "runtime", store, identity.key(), func() ([]byte, error) {
		// A .i file is already preprocessed and retains system-header markers.
		sourcePath := filepath.Join(directory, "runtime.i")
		if err := os.WriteFile(sourcePath, []byte(preprocessed), 0o600); err != nil {
			snapshotWriteFailed = true
			return nil, err
		}
		args := append(append([]string{}, identity.Flags...), "-c", sourcePath, "-o", objectPath)
		if err := runNativeGNUCommand(ctx, "compile", commandTimeout, toolchain.Path, args...); err != nil {
			return nil, buildStep("compile", "runtime.c", directory, err)
		}
		return readArtifact(objectPath)
	}, validateLinuxRuntimeObject, func(object []byte) error {
		if err := os.WriteFile(objectPath, object, 0o600); err != nil {
			return err
		}
		var handled bool
		var err error
		if openUnit != nil && linuxReleaseUnitCacheEligible(toolchain, profile, unitSource, environment) {
			preprocessCtx, stopPreprocess := context.WithTimeout(ctx, commandTimeout)
			handled, err = linkLinuxReleaseUnit(preprocessCtx, directory, unitSource, identity, openUnit, func(args ...string) error {
				return runNativeGNUCommand(ctx, "compile", commandTimeout, toolchain.Path, args...)
			}, func() error {
				return buildStep("link", "executable", directory, runNativeGNUCommand(ctx, "link", commandTimeout, toolchain.Path,
					filepath.Join(directory, "unit.o"), objectPath, "-o", executablePath))
			})
			stopPreprocess()
		} else {
			observeNativeObject(ctx, "unit", "ineligible")
		}
		if !handled {
			args := append(append([]string{}, flags...), unitPath, objectPath, "-o", executablePath)
			if final != nil {
				instrumented := append(args, "-MD", "-MT", "fairy", "-MF", filepath.Join(directory, "unit.d"), "-Wl,--dependency-file="+filepath.Join(directory, "link.d"))
				err = runNativeGNUCommand(ctx, "compile/link", commandTimeout, toolchain.Path, instrumented...)
				if err == nil {
					<-probeDone
					final.capture(directory, verbose, nil)
				} else if !buildInterrupted(err) {
					// Older linkers may lack --dependency-file.
					final = nil
				}
			}
			if final == nil {
				err = runNativeGNUCommand(ctx, "compile/link", commandTimeout, toolchain.Path, args...)
			}
			err = buildStep("compile/link", "unit.c", directory, err)
		}
		if err != nil {
			return err
		}
		contents, err = readArtifact(executablePath)
		return err
	})
	if snapshotWriteFailed {
		return uncached("snapshot_unavailable")
	}
	if err == nil && ctx.Err() != nil {
		return Artifact{}, buildStep("link", "executable", directory, ctx.Err())
	}
	return Artifact{Bytes: contents, Toolchain: toolchain, Profile: profile, ConsumerMode: C11ConsumerMode, RuntimeCache: status}, err
}

func linuxSnapshotObjectIdentity(toolchain Toolchain, profile Profile, compiler []byte, flags, environment []string) runtimeObjectIdentity {
	return runtimeObjectIdentity{CompilerPath: toolchain.Path, CompilerVersion: toolchain.Version,
		CompilerDigest: sha256.Sum256(compiler), Target: string(toolchain.Target), Libc: toolchain.Libc,
		Mode: C11ConsumerMode, Profile: profile, Flags: linuxRuntimeSnapshotFlags(toolchain.Name, flags), Environment: environment}
}

func linuxRuntimeSnapshotFlags(compilerName string, flags []string) []string {
	result := append([]string{}, flags...)
	// Include the input kind in the exact-input cache identity as well.
	result = append(result, "-x", "cpp-output")
	if compilerName == "clang" {
		// Clang diagnoses its own GNU line markers even in .i input. Preserve
		// their system-header semantics, but allow this transport
		// extension only. Original preprocessing and generated unit compilation
		// retain the unmodified strict flags; all other warnings remain errors.
		result = append(result, "-Wno-gnu-line-marker")
	}
	return result
}

func validateLinuxRuntimeObject(object []byte) error {
	file, err := elf.NewFile(bytes.NewReader(object))
	if err != nil {
		return err
	}
	defer file.Close()
	if file.Type != elf.ET_REL || file.Class != elf.ELFCLASS64 || file.Machine != elf.EM_X86_64 || file.Data != elf.ELFDATA2LSB {
		return fmt.Errorf("runtime object must be a little-endian AMD64 ELF relocatable")
	}
	return nil
}
