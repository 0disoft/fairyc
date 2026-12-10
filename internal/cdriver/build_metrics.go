package cdriver

import (
	"context"
	"sync"
	"time"
)

type nativeMetricsKey struct{}

// NativeBuildMetrics collects tool work for one build, including parallel
// commands and retries. It contains no paths, arguments or environment values.
type NativeBuildMetrics struct {
	mu      sync.Mutex
	steps   map[string]NativeToolWork
	objects map[string]map[string]int
}

type NativeToolWork struct {
	Calls       int   `json:"calls"`
	Nanoseconds int64 `json:"nanoseconds"`
}

type NativeBuildObservations struct {
	Steps   map[string]NativeToolWork `json:"steps"`
	Objects map[string]map[string]int `json:"objects"`
}

func ObserveNativeBuild(ctx context.Context) (context.Context, *NativeBuildMetrics) {
	metrics := &NativeBuildMetrics{steps: make(map[string]NativeToolWork), objects: make(map[string]map[string]int)}
	return context.WithValue(ctx, nativeMetricsKey{}, metrics), metrics
}

// Observations is read after the driver has joined its tool workers.
func (metrics *NativeBuildMetrics) Observations() NativeBuildObservations {
	return NativeBuildObservations{Steps: metrics.steps, Objects: metrics.objects}
}

func startNativeStep(ctx context.Context, stage string) func() {
	metrics, _ := ctx.Value(nativeMetricsKey{}).(*NativeBuildMetrics)
	if metrics == nil {
		return func() {}
	}
	start := time.Now()
	return func() {
		elapsed := time.Since(start)
		metrics.mu.Lock()
		work := metrics.steps[stage]
		work.Calls++
		work.Nanoseconds += elapsed.Nanoseconds()
		metrics.steps[stage] = work
		metrics.mu.Unlock()
	}
}

func observeNativeObject(ctx context.Context, kind, reason string) {
	metrics, _ := ctx.Value(nativeMetricsKey{}).(*NativeBuildMetrics)
	if metrics == nil {
		return
	}
	metrics.mu.Lock()
	defer metrics.mu.Unlock()
	counts := metrics.objects[kind]
	if counts == nil {
		counts = make(map[string]int)
		metrics.objects[kind] = counts
	}
	counts[reason]++
}
