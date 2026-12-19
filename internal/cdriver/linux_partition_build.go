package cdriver

import (
	"context"
	"crypto/sha256"
	"debug/elf"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/target"
)

// CPartitions is compiler-owned structured C, never an arbitrary input filename
// list. Only fixed ASCII names are materialized in an exclusive temp directory.
type CPartitions struct {
	Incremental bool
	SourceDebug bool
	Header      string
	Sources     []string
}

func BuildLinuxPartitions(toolchain Toolchain, profile Profile, parts CPartitions, support string) (Artifact, error) {
	return buildLinuxPartitions(toolchain, profile, parts, support, nil)
}

func buildLinuxPartitions(toolchain Toolchain, profile Profile, parts CPartitions, support string, application *linuxbuild.Project) (artifact Artifact, err error) {
	return buildLinuxPartitionsControlled(toolchain, profile, parts, support, application, NativeBuildControl{})
}

func buildLinuxPartitionsControlled(toolchain Toolchain, profile Profile, parts CPartitions, support string, application *linuxbuild.Project, control NativeBuildControl) (artifact Artifact, err error) {
	arm64 := toolchain.Target == target.AArch64LinuxGNU
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" && !(arm64 && runtime.GOARCH == "arm64") {
		return Artifact{}, fmt.Errorf("partitioned C build requires linux/amd64")
	}
	if toolchain.Target != target.X8664LinuxGNU && !arm64 || toolchain.Path == "" || (toolchain.Name != "gcc" && toolchain.Name != "clang") || (profile != LowProfile && profile != OptimizedProfile) {
		return Artifact{}, fmt.Errorf("invalid partitioned Linux C toolchain or profile")
	}
	if arm64 && (toolchain.Name != "gcc" || application != nil) {
		return Artifact{}, fmt.Errorf("ARM64 preview partitions require GCC and generated C inputs")
	}
	var libraries []string
	if application != nil {
		libraries, err = application.LibraryArguments()
		if err != nil {
			return Artifact{}, err
		}
	}
	generatedCount := len(parts.Sources)
	if application != nil {
		parts.Sources = append([]string(nil), parts.Sources...)
		for _, input := range application.CInputs {
			parts.Sources = append(parts.Sources, string(input.Data))
		}
	}
	if err := validateCPartitions(parts, support); err != nil {
		return Artifact{}, err
	}
	stats := preparePartitionMemory(partitionSourceBytes(parts, support))
	directory, err := os.MkdirTemp("", "fairyc-bootstrap-parts-")
	if err != nil {
		return Artifact{}, err
	}
	defer os.RemoveAll(directory)
	// Implicit limits keep the shared deadline for the entire partition build.
	// An explicit limit gives linking its own phase clock.
	ctx, cancel := context.WithTimeout(control.context(), buildTimeout(control.CompileTimeout, commandTimeout))
	defer cancel()
	write := func(name, contents string) error {
		return os.WriteFile(filepath.Join(directory, name), []byte(contents), 0600)
	}
	if err := write("fy_bootstrap.h", parts.Header); err != nil {
		return Artifact{}, err
	}
	var verified *verifiedNativeInputs
	environment := os.Environ()
	if application != nil && application.Verified != nil {
		environment = verifiedGNUEnvironment()
		system, err := verifiedGNUHeaderRoots(ctx, toolchain.Path, directory, environment)
		if err != nil {
			return Artifact{}, buildStep("preprocess", "system headers", directory, err)
		}
		verified, err = stageVerifiedNativeInputs(directory, application.Root, "fy_bootstrap.h", application.Verified, system)
		if err != nil {
			return Artifact{}, err
		}
	}
	sources := append(append([]string(nil), parts.Sources...), support)
	objects := make([]string, len(sources))
	var digests [][32]byte
	if control.Lock != nil {
		digests = make([][32]byte, len(sources))
	}
	for index, source := range sources {
		if err := ctx.Err(); err != nil {
			return Artifact{}, buildStep("stage compile input", fmt.Sprintf("part_%d.c", index), directory, err)
		}
		if err := write(fmt.Sprintf("part_%d.c", index), source); err != nil {
			return Artifact{}, err
		}
		if digests != nil {
			digests[index] = sourceDigest(source)
		}
		objects[index] = fmt.Sprintf("part_%d.o", index)
	}
	flags := compilerArguments(profile, nil)
	var cache *linuxPartitionCache
	if control.Lock != nil {
		if err := control.Lock.prepareTools(ctx, toolchain); err != nil {
			return Artifact{}, err
		}
	}
	if parts.SourceDebug {
		if arm64 || profile != LowProfile {
			return Artifact{}, fmt.Errorf("source debugging requires Linux AMD64 development profile")
		}
		flags = append(flags, "-g", "-fno-omit-frame-pointer", "-fdebug-prefix-map="+directory+"=.")
	} else if control.Lock != nil {
		if verified == nil && !arm64 && !control.explicitLimits() && len(sources) <= maxCachedPartitions && eligibleFinalGCC(toolchain.Path) {
			cache = newLinuxPartitionCache(ctx, toolchain, profile, flags, directory, parts.Header, len(sources), false)
		}
	} else if verified == nil && !arm64 {
		cache = newLinuxPartitionCache(ctx, toolchain, profile, flags, directory, parts.Header, generatedCount, application == nil)
	}
	cacheCount := generatedCount
	// Runtime support has no dependency on the private declarations.
	// Its exact preprocessed snapshot has its own cache domain.
	if parts.Incremental && application == nil && profile == LowProfile && generatedCount < maxCachedPartitions {
		cacheCount++
	}
	if control.Lock != nil {
		cacheCount = len(sources)
	}
	var reused []packagecache.Record
	var snapshotHits []bool
	if cache != nil {
		defer cache.close()
		reused = make([]packagecache.Record, cacheCount)
		snapshotHits = make([]bool, cacheCount)
	}
	var evidence *partitionEvidence
	if control.Lock == nil && cache != nil && parts.Incremental && application == nil && profile == LowProfile && control.Final != nil && control.Final.gcc == toolchain.Path {
		evidence = control.Final.startPartitionEvidence(ctx, directory, parts, cache, objects)
		if evidence != nil {
			defer func() { <-evidence.done }()
		}
	}
	stats.GOMAXPROCS = runtime.GOMAXPROCS(0)
	stats.AvailableMemoryBytes = availableCompileMemory()
	stats.Workers = min(len(sources), linuxCompileWorkers(stats.GOMAXPROCS, stats.AvailableMemoryBytes))
	if control.workerLimit > 0 {
		stats.Workers = min(stats.Workers, control.workerLimit)
	}
	defer func() {
		if err != nil {
			err = &PartitionBuildError{Stats: stats, Err: err}
		}
	}()
	compile := func(ctx context.Context, index int, allowReuse bool) error {
		partName := fmt.Sprintf("part_%d.c", index)
		sourceName := partName
		args := append([]string(nil), flags...)
		if application != nil && index >= generatedCount && index < len(parts.Sources) {
			sourceName = application.CInputs[index-generatedCount].Name
			root := application.Root
			if verified != nil {
				root = verified.local
			}
			sourceDir := filepath.Join(root, filepath.Dir(filepath.FromSlash(sourceName)))
			args = append(args, "-iquote", sourceDir, "-I", ".", "-I", root)
		}
		if index == len(parts.Sources) {
			sourceName += " (runtime)"
		}
		report := partName + ".d"
		if verified != nil || control.Lock != nil {
			args = append(args, "-MD", "-MF", report, "-MT", "fairy")
		}
		if allowReuse && cache != nil && control.Lock != nil {
			lane := "partition"
			if index == len(parts.Sources) {
				lane = "runtime"
			} else if index >= generatedCount {
				lane = "application"
			}
			if available, record := cache.materializeLocked(ctx, directory, partName, sources[index], objects[index], lane, args, digests[index], control.Lock); available {
				reused[index] = record
				return nil
			}
		}
		args = append(args, "-c", partName, "-o", objects[index])
		if err := runNativePartitionCommand(ctx, "compile", toolchain.Path, directory, environment, args...); err != nil {
			return buildStep("compile", sourceName, directory, err)
		}
		if verified != nil {
			if err := verified.checkGNUReport(filepath.Join(directory, report), directory, partName); err != nil {
				return fmt.Errorf("compile %s: %w", sourceName, err)
			}
		}
		object, err := readArtifact(filepath.Join(directory, objects[index]))
		if err != nil {
			return err
		}
		if arm64 {
			return inspectLinuxTargetELF(toolchain.Target, object, elf.ET_REL)
		}
		return validateLinuxRuntimeObject(object)
	}
	err = compileParallel(ctx, stats.Workers, len(sources), func(ctx context.Context, index int) error {
		if cache != nil && control.Lock == nil && index < cacheCount {
			available, record, snapshotHit := cache.materialize(ctx, directory, fmt.Sprintf("part_%d.c", index), sources[index], objects[index], index == generatedCount)
			if available {
				reused[index] = record
				snapshotHits[index] = snapshotHit
				return nil
			}
		} else if cache == nil && index < generatedCount {
			observeNativeObject(ctx, "partition", "ineligible")
		}
		return compile(ctx, index, true)
	})
	if err != nil {
		var step *BuildStepError
		if !errors.As(err, &step) {
			err = buildStep("compile", "partitions", directory, err)
		}
		return Artifact{}, err
	}
	var reusedIndexes []int
	for index, record := range reused {
		if len(record.Artifacts) != 0 {
			reusedIndexes = append(reusedIndexes, index)
			if index < generatedCount {
				stats.GeneratedObjectHits++
			}
			if snapshotHits[index] {
				stats.GeneratedSnapshotHits++
			}
		}
	}
	stats.GeneratedObjectCompiles = generatedCount - stats.GeneratedObjectHits
	if err := write("objects.rsp", strings.Join(objects, "\n")+"\n"); err != nil {
		return Artifact{}, err
	}
	// These are already strict-compiled objects. C-only flags at link time can
	// trigger Clang's unused-command-line-argument diagnostic.
	args := append([]string{"@objects.rsp", "-o", "program"}, libraries...)
	if control.Lock != nil {
		args = append(args, "-Wl,--dependency-file=link.d")
	}
	linkCtx := ctx
	if control.explicitLimits() {
		var finishLink context.CancelFunc
		linkCtx, finishLink = context.WithTimeout(control.context(), buildTimeout(control.LinkTimeout, commandTimeout))
		defer finishLink()
	}
	var linkErr error
	if evidence != nil {
		linkErr = runNativePartitionCommand(linkCtx, "link", toolchain.Path, directory, nil, append(args, "-Wl,--dependency-file=link.d")...)
		if linkErr == nil {
			<-evidence.done
			control.Final.capture(directory, evidence.verbose, evidence.generated)
		}
	}
	if evidence == nil || linkErr != nil && !buildInterrupted(linkErr) {
		linkErr = runNativePartitionCommand(linkCtx, "link", toolchain.Path, directory, nil, args...)
	}
	if linkErr != nil && !buildInterrupted(linkErr) && ctx.Err() == nil && len(reusedIndexes) != 0 {
		// A bounded cache recovery uses the ordinary source build, preserving
		// its diagnostics even when an otherwise valid ELF object cannot link.
		err = compileParallel(ctx, stats.Workers, len(reusedIndexes), func(ctx context.Context, index int) error {
			observeNativeObject(ctx, "partition", "link_rejected")
			return compile(ctx, reusedIndexes[index], false)
		})
		if err != nil {
			return Artifact{}, err
		}
		stats.GeneratedObjectCompiles += stats.GeneratedObjectHits
		linkErr = runNativePartitionCommand(linkCtx, "link", toolchain.Path, directory, nil, args...)
		if linkErr == nil {
			for _, index := range reusedIndexes {
				cache.store.DeleteIfMatch(reused[index])
			}
		}
	}
	if linkErr != nil {
		return Artifact{}, buildStep("link", "partitions", directory, linkErr)
	}
	if control.Lock != nil {
		generated := sha256.New()
		for _, digest := range digests {
			fmt.Fprintf(generated, "%x", digest)
		}
		var headerDigest [32]byte
		if cache != nil {
			headerDigest = cache.header
		} else {
			headerDigest = sourceDigest(parts.Header)
		}
		control.Lock.Inputs += fmt.Sprintf(" header=%x units=%x", headerDigest, generated.Sum(nil))
		if err := control.Lock.capture(ctx, toolchain, directory, flags, libraries, len(sources)); err != nil {
			return Artifact{}, err
		}
		if c := control.Final; c != nil && c.gcc == toolchain.Path {
			c.evidence = control.Lock.evidence
			c.captureLocked(ctx, directory, len(sources), application, control.Lock)
		}
	}
	image, err := readArtifact(filepath.Join(directory, "program"))
	if err != nil {
		return Artifact{}, err
	}
	if err := inspectLinuxTargetELF(toolchain.Target, image, elf.ET_EXEC, elf.ET_DYN); err != nil {
		return Artifact{}, err
	}
	if err := control.context().Err(); err != nil {
		return Artifact{}, buildStep("link", "partitions", directory, err)
	}
	return Artifact{Bytes: image, Toolchain: toolchain, Profile: profile, ConsumerMode: C11ConsumerMode, RuntimeCache: RuntimeCacheBypass, PartitionBuild: &stats}, nil
}

func partitionSourceBytes(parts CPartitions, support string) int {
	total := len(parts.Header) + len(support)
	for _, source := range parts.Sources {
		total += len(source)
	}
	return total
}

func validateCPartitions(parts CPartitions, support string) error {
	if len(parts.Header) == 0 || len(parts.Header) > 8<<20 || len(parts.Sources) < 2 || len(parts.Sources) > 4096 || len(support) == 0 || len(support) > 8<<20 {
		return fmt.Errorf("invalid bounded bootstrap C partitions")
	}
	total := len(parts.Header) + len(support)
	for _, source := range parts.Sources {
		if len(source) == 0 || len(source) > 8<<20 {
			return fmt.Errorf("invalid bounded bootstrap C partition")
		}
		total += len(source)
	}
	if total > 96<<20 {
		return fmt.Errorf("bootstrap C partitions exceed 96 MiB")
	}
	return nil
}

func runPartitionCommand(ctx context.Context, compiler, directory string, args ...string) error {
	return runPartitionCommandEnv(ctx, compiler, directory, os.Environ(), args...)
}

func runNativePartitionCommand(ctx context.Context, phase, compiler, directory string, environment []string, args ...string) error {
	defer startNativeStep(ctx, phase)()
	if environment == nil {
		environment = os.Environ()
	}
	return runPartitionCommandEnv(ctx, compiler, directory, environment, args...)
}

func runPartitionCommandEnv(ctx context.Context, compiler, directory string, environment []string, args ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, compiler, args...)
	configureToolCancellation(cmd)
	cmd.Dir = directory
	cmd.Env = append(slices.Clone(environment), "LC_ALL=C", "LANG=C", "TMPDIR="+directory)
	cmd.WaitDelay = 2 * time.Second
	output := &boundedBuffer{}
	cmd.Stdout, cmd.Stderr = output, output
	err := cmd.Run()
	if err != nil && cmd.Process != nil && cmd.Cancel != nil {
		_ = cmd.Cancel()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if output.truncated {
		return fmt.Errorf("C toolchain command exceeded %d output bytes", maxProcessOutput)
	}
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(output.String()))
	}
	return nil
}
