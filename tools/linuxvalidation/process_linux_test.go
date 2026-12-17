package main

import (
	"context"
	"testing"
	"time"
)

func TestProcess(t *testing.T) {
	dir := t.TempDir()
	if r := invoke(t.Context(), dir, dir, "missing", []string{"not-a-linux-validation-tool"}, 1); r["effectiveExitCode"] != 127 || r["launchError"] == nil {
		t.Fatal(r)
	}
	for _, want := range []int{124, 130} {
		ctx, cancel := context.WithCancel(t.Context())
		if want == 130 {
			time.AfterFunc(200*time.Millisecond, cancel)
		}
		start := time.Now()
		r := invoke(ctx, dir, dir, "session", []string{"sh", "-c", "sleep 10 & wait"}, 1)
		cancel()
		if r["exitCode"] != -9 || r["effectiveExitCode"] != want || r["timedOut"] != (want == 124) || r["interrupted"] != (want == 130) || time.Since(start) > 5*time.Second {
			t.Fatal(r)
		}
	}
}
