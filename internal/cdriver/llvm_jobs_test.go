package cdriver

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLLVMOrderedFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ready := make(chan struct{})
	joined := make(chan struct{})
	first := errors.New("first source")
	jobs := []llvmJob{
		{run: func(ctx context.Context) (bool, error) {
			select {
			case <-joined:
				return false, first
			case <-ctx.Done():
				return false, ctx.Err()
			}
		}},
		{run: func(ctx context.Context) (bool, error) {
			select {
			case <-ready:
				return false, errors.New("second source")
			case <-ctx.Done():
				return false, ctx.Err()
			}
		}},
		{run: func(ctx context.Context) (bool, error) {
			close(ready)
			<-ctx.Done()
			close(joined)
			return false, ctx.Err()
		}},
		{run: func(context.Context) (bool, error) { t.Error("started after failure"); return false, nil }},
	}
	if err := runLLVMJobs(ctx, jobs, 3); err != first {
		t.Fatal(err)
	}
	cancel()
	if err := runLLVMJobs(ctx, jobs, 3); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestLLVMJobBudget(t *testing.T) {
	for _, tc := range []struct{ request, count, max int }{{1, 100, 1}, {0, 8, 4}, {16, 2, 2}, {99, 100, 16}} {
		if n := llvmWorkers(tc.request, tc.count); n < 1 || n > tc.max {
			t.Fatal(tc, n)
		}
	}
}
