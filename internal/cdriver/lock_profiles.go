package cdriver

import (
	"context"
	"fmt"
	"runtime"
)

// BuildLockProfiles uses the same generated C for two optimization levels.
// The trap variant stays fixed. Each build gets its own staging directory,
// compiler flags, dependency reports, linker invocation and native digest.
func BuildLockProfiles(tc NativeToolchain, opts NativeBuildOptions, releaseInputs string) (string, error) {
	dev := opts.Control.Lock
	gcc, linux := tc.(linuxNativeToolchain)
	_, windows := tc.(windowsNativeToolchain)
	if (!linux && !windows) || dev == nil || dev.Expected != "" || opts.Control.Final != nil || opts.Profile != LowProfile ||
		opts.Partitions == nil || opts.Partitions.SourceDebug || opts.Linux != nil || opts.Control.explicitLimits() {
		return "", fmt.Errorf("invalid native lock profile pair")
	}
	ctx := opts.Control.context()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	release := opts
	release.Profile = OptimizedProfile
	workers := linuxCompileWorkers(runtime.GOMAXPROCS(0), availableCompileMemory())
	if windows || workers < 2 || partitionSourceBytes(*opts.Partitions, opts.RuntimeSource) > 2<<20 || !eligibleFinalGCC(gcc.toolchain.Path) {
		if _, err := tc.Build(opts); err != nil {
			return "", err
		}
		release.Control.Lock = dev.variant(releaseInputs)
		_, err := tc.Build(release)
		return release.Control.Lock.Digest, err
	}

	// Seed tool identity once before sharing it. The two compilers together
	// may consume at most the existing partition worker budget.
	probe, stop := context.WithTimeout(ctx, commandTimeout)
	err := dev.prepareTools(probe, gcc.toolchain)
	stop()
	if err != nil {
		return "", err
	}
	release.Control.Lock = dev.variant(releaseInputs)
	opts.Control.workerLimit = workers / 2
	release.Control.workerLimit = workers - workers/2
	release.Control.Context, stop = context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() {
		_, err := tc.Build(release)
		done <- err
	}()
	_, devErr := tc.Build(opts)
	if devErr != nil {
		stop()
	}
	releaseErr := <-done
	if devErr != nil {
		return "", devErr
	}
	return release.Control.Lock.Digest, releaseErr
}

func (l *NativeLock) variant(inputs string) *NativeLock {
	return &NativeLock{Inputs: inputs, msvc: l.msvc, tools: l.tools, observed: l.observed}
}
