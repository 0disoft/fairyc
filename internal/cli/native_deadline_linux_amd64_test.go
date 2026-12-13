package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/clihelp"
)

func TestNativeDeadlineTerminatesToolTreeAndKeepsOutput(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("requires GCC to drive the native test")
	}
	root, tools := t.TempDir(), t.TempDir()
	writeNativeWorkspace(t, root, true)
	if code, _, diag := runForTest([]string{"build"}, root); code != ExitSuccess {
		t.Fatalf("baseline build: %d %s", code, diag)
	}
	previous := readNativeTestArtifact(t, root, "build/app")
	const wrapper = `#!/bin/sh
phase=probe
for arg in "$@"; do
    case "$arg" in
        part_0.c|unit.c|*/unit.c) phase=compile; break ;;
        -c) phase=other; continue ;;
        -o) if [ "$phase" != other ]; then phase=link; fi ;;
    esac
done
if [ "$phase" = "$FAIRYC_TEST_NATIVE_STAGE" ]; then
    sleep 30 &
    child=$!
    printf '%s\n' "$child" >"$FAIRYC_TEST_NATIVE_CHILD"
    wait "$child"
fi
exec "$FAIRYC_TEST_NATIVE_GCC" "$@"
`
	if err := os.WriteFile(filepath.Join(tools, "gcc"), []byte(wrapper), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAIRYC_TEST_NATIVE_GCC", gcc)
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	prepareNativeProfile(t, root)
	for _, locked := range []bool{false, true} {
		t.Run(fmt.Sprintf("locked=%t", locked), func(t *testing.T) {
			t.Run("compile deadline", func(t *testing.T) {
				proveLinuxNativeInterrupted(t, root, previous, locked, "compile", "1", "10", false)
			})
			t.Run("link deadline", func(t *testing.T) {
				proveLinuxNativeInterrupted(t, root, previous, locked, "link", "10", "1", false)
			})
			t.Run("caller cancellation", func(t *testing.T) {
				proveLinuxNativeInterrupted(t, root, previous, locked, "compile", "10", "10", true)
			})
		})
	}
}

func proveLinuxNativeInterrupted(t *testing.T, root string, previous []byte, locked bool, stage, compileLimit, linkLimit string, cancelCaller bool) {
	t.Helper()
	// The caller cancels every worker at once. Isolate the instrumented
	// partition so a sibling cannot report cancellation first.
	if locked && cancelCaller {
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	}
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	t.Setenv("FAIRYC_TEST_NATIVE_STAGE", stage)
	t.Setenv("FAIRYC_TEST_NATIVE_CHILD", pidFile)
	args := []string{"build", "--timings", clihelp.CompileTimeoutFlag, compileLimit, clihelp.LinkTimeoutFlag, linkLimit}
	if locked {
		args = append(args, "--locked", "--json")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var out, diag strings.Builder
	done := make(chan int, 1)
	go func() { done <- RunWithContext(ctx, args, root, strings.NewReader(""), &out, &diag) }()
	var pid int
	for pid == 0 && ctx.Err() == nil {
		data, _ := os.ReadFile(pidFile)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		if pid == 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
	want := "context deadline exceeded"
	wantReason := "timeout"
	if cancelCaller {
		cancel()
		want = "context canceled"
		wantReason = "canceled"
	}
	code := <-done
	if pid <= 0 {
		t.Fatalf("compiler child did not start: %d %s", code, diag.String())
	}
	process := fmt.Sprintf("/proc/%d/stat", pid)
	stopBy := time.Now().Add(2 * time.Second)
	for {
		stat, err := os.ReadFile(process)
		// A reaped child can disappear before open (ENOENT) or during read (ESRCH).
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		// WSL/container reapers can leave a terminated descendant as a zombie.
		close := strings.LastIndexByte(string(stat), ')')
		if close >= 0 && len(stat) > close+2 && stat[close+2] == 'Z' {
			break
		}
		if time.Now().After(stopBy) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("native tool child %d remained active after build returned", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
	unit := "unit.c"
	if stage == "link" {
		unit = "executable"
	}
	if locked {
		unit = "part_0.c"
		if stage == "link" {
			unit = "partitions"
		}
	}
	if code != ExitBuildFailure || out.Len() != 0 || !strings.Contains(diag.String(), stage+" "+unit) ||
		!strings.Contains(diag.String(), want) || !bytes.Equal(readNativeTestArtifact(t, root, "build/app"), previous) {
		t.Fatalf("controlled %s: code %d, stdout %q, stderr %q", stage, code, out.String(), diag.String())
	}
	diagnostic, timing, found := strings.Cut(diag.String(), "\n")
	var report nativeBuildTimingsReport
	if !found || !strings.Contains(diagnostic, want) || json.Unmarshal([]byte(timing), &report) != nil ||
		report.Schema != "fairyc.native-build-timings/v1" || report.Failure == nil ||
		report.Failure.Stage != stage || report.Failure.Reason != wantReason ||
		report.ElapsedNS <= 0 || report.Steps[stage].Nanoseconds <= 0 {
		t.Fatalf("controlled %s timings: %q", stage, diag.String())
	}
}

func TestNativeCommandCancellation(t *testing.T) {
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, args := range [][]string{
		{"build"}, {"run"}, {"test", "--native", "--jobs", "2"},
		{"build-lib", "--output", "build/test.zip", "--export", "main::main=fairy_entry"},
	} {
		var out, diag strings.Builder
		code := RunWithContext(ctx, args, root, strings.NewReader(""), &out, &diag)
		if code != ExitBuildFailure || out.Len() != 0 || !strings.Contains(diag.String(), "context canceled") {
			t.Fatalf("%v: status %d stdout %q stderr %q", args, code, out.String(), diag.String())
		}
	}
	if _, err := os.Stat(filepath.Join(root, "fairy.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("canceled preparation touched the lock: %v", err)
	}
}

func TestNativeArchiveCancellation(t *testing.T) {
	root, tools := cABIExampleWorkspace(t), t.TempDir()
	marker := filepath.Join(tools, "started")
	t.Setenv("FAIRYC_TEST_ARCHIVE_STARTED", marker)
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	const wrapper = "#!/bin/sh\n: > \"$FAIRYC_TEST_ARCHIVE_STARTED\"\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(tools, "ar"), []byte(wrapper), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var out, diag strings.Builder
	done := make(chan int, 1)
	go func() {
		args := []string{"build-lib", "--output", "build/test.zip", "--export", "selection::minimum=fairy_min"}
		done <- RunWithContext(ctx, args, root, strings.NewReader(""), &out, &diag)
	}()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case code := <-done:
			if code != ExitBuildFailure || out.Len() != 0 || !strings.Contains(diag.String(), "archive C library") ||
				!strings.Contains(diag.String(), "context canceled") {
				t.Fatalf("archive: status %d stdout %q stderr %q", code, out.String(), diag.String())
			}
			if _, err := os.Stat(filepath.Join(root, "build", "test.zip")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("canceled archive was published: %v", err)
			}
			return
		case <-ticker.C:
			if _, err := os.Stat(marker); err == nil {
				cancel()
			}
		}
	}
}
