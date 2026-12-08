package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cruntime"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/target"
)

const cxxWorkspace = `module main;
struct Pair { i32 first; i32 second; }
@repr(C) struct Basket { u8[3] values; i32 total; }
fn i32 decimal(Pair pair) { return pair.first * 10 + pair.second; }
fn u8 at(Basket basket, usize index) { return basket.values[index]; }
fn i32 main() {
    var i32 step = 0;
    let Pair pair = Pair{.second = { step = step + 1; step }, .first = { step = step + 1; step }};
    let Basket basket = Basket{.values = [20, 21, 22], .total = decimal(pair)};
    assert(step == 2);
    return basket.total + (at(basket, 1) as i32);
}
`

func TestExperimentalWorkspaceEmitCXXContract(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeEmitWorkspace(t, root, true)
	writeWorkspaceFile(t, root, "src/main.fy", cxxWorkspace)
	for _, id := range []target.ID{target.X8664LinuxGNU, target.X8664WindowsMSVC} {
		args := []string{"experimental", experimentalWorkspaceCXXCommand, "--target", string(id)}
		code, cpp, stderr := runForTest(args, root)
		if code != ExitSuccess || stderr != "" {
			t.Fatalf("%s emission = (%d, %q)", id, code, stderr)
		}
		for _, want := range []string{string(id), "requires C++23", "static_assert(", "alignof(", "Basket{}", "extern \"C\" [[noreturn]]", "int main(void)"} {
			if !strings.Contains(cpp, want) {
				t.Errorf("%s source lacks %q", id, want)
			}
		}
		for _, unwanted := range []string{"_Static_assert", "_Alignof", "_Noreturn", "(struct Basket){"} {
			if strings.Contains(cpp, unwanted) {
				t.Errorf("%s source contains C spelling %q", id, unwanted)
			}
		}
		lockPath := filepath.Join(root, lockfile.FileName)
		before, err := os.ReadFile(lockPath)
		if err != nil {
			t.Fatal(err)
		}
		timestamp := time.Unix(1_700_000_000, 0)
		if err := os.Chtimes(lockPath, timestamp, timestamp); err != nil {
			t.Fatal(err)
		}
		code, again, stderr := runForTest(append(args, "--locked"), root)
		if code != ExitSuccess || again != cpp || stderr != "" {
			t.Fatalf("%s locked emission = (%d, equal=%t, %q)", id, code, again == cpp, stderr)
		}
		after, err := os.ReadFile(lockPath)
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(lockPath)
		if err != nil || !bytes.Equal(before, after) || !info.ModTime().Equal(timestamp) {
			t.Fatalf("%s locked emission touched fairy.lock: %v", id, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "build")); !os.IsNotExist(err) {
		t.Fatalf("experimental emission created a build directory: %v", err)
	}
}

func TestExperimentalWorkspaceEmitCXXRejectsUnsupportedFeatures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, source, diagnostic string
	}{
		{"foreign", "unsafe extern C fn i32 other(); fn i32 main() { return unsafe { other() }; }", "foreign calls"},
		{"borrow", "fn i32 main() { let i32 value = 42; let ref i32 held = ref value; return *held; }", "does not support"},
		{"tagged", "fn i32 main() { let Option<i32> value = .some(42); return 0; }", "does not support"},
		{"record-field", "@repr(C) struct Packet { i32 mutable; } fn i32 main() { let Packet p = Packet{.mutable = 42}; return p.mutable; }", "reserved identifier"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeEmitWorkspace(t, root, true)
			writeWorkspaceFile(t, root, "src/main.fy", "module main;\n"+test.source+"\n")
			code, stdout, stderr := runForTest([]string{"experimental", experimentalWorkspaceCXXCommand, "--target", string(target.X8664LinuxGNU)}, root)
			if code != ExitInvalidInvocation || stdout != "" || !strings.Contains(stderr, test.diagnostic) ||
				!regexp.MustCompile(`main\.fy:[0-9]+-[0-9]+:`).MatchString(stderr) {
				t.Fatalf("emission = (%d, %q, %q)", code, stdout, stderr)
			}
		})
	}
}

func TestExperimentalWorkspaceEmitCXXNativeParity(t *testing.T) {
	if os.Getenv("FAIRYC_RUN_CXX23_PARITY") != "1" {
		t.Skip("set FAIRYC_RUN_CXX23_PARITY=1 with a native C11 and C++23 toolchain")
	}
	var id target.ID
	switch runtime.GOOS {
	case "windows":
		id = target.X8664WindowsMSVC
	case "linux":
		id = target.X8664LinuxGNU
	default:
		t.Fatalf("native parity toolchain is undefined for %s", runtime.GOOS)
	}
	root := t.TempDir()
	writeEmitWorkspace(t, root, true)
	trapRuntime, err := cruntime.ScalarSource(cruntime.NativeTrapExitBase)
	if err != nil {
		t.Fatal(err)
	}
	writeWorkspaceFile(t, root, "trap.c", trapRuntime)
	runtimeObject := "trap.o"
	if runtime.GOOS == "windows" {
		runtimeObject = "trap.obj"
		runCXXCompiler(t, root, "cl", "/nologo", "/std:c11", "/W4", "/WX", "/c", "trap.c", "/Fo"+runtimeObject)
	} else {
		runCXXCompiler(t, root, "gcc", "-std=c11", "-Wall", "-Wextra", "-Werror", "-pedantic-errors", "-c", "trap.c", "-o", runtimeObject)
	}
	for _, fixture := range []struct {
		name string
		src  string
		want int
	}{
		{"order", cxxWorkspace, 42},
		{"bounds", strings.Replace(cxxWorkspace, "at(basket, 1)", "at(basket, 3)", 1), cxxTrapStatus(t, "bounds")},
		{"assert", "module main; fn i32 main() { assert(false); return 0; }", cxxTrapStatus(t, "assertion-failed")},
		{"division", "module main; fn i64 divide(i64 a, i64 b) { return a / b; } fn i32 main() { return if (divide(42, 0) == 42) { 42 } else { 1 }; }", cxxTrapStatus(t, "division-by-zero")},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			writeWorkspaceFile(t, root, "src/main.fy", fixture.src)
			type result struct {
				stdout, stderr string
				code           int
			}
			var baseline result
			for _, unit := range []struct{ command, extension string }{
				{experimentalWorkspaceCCommand, ".c"}, {experimentalWorkspaceCXXCommand, ".cpp"},
			} {
				code, source, stderr := runForTest([]string{"experimental", unit.command, "--target", string(id)}, root)
				if code != ExitSuccess || stderr != "" {
					t.Fatalf("%s emission = (%d, %q)", unit.extension, code, stderr)
				}
				sourcePath := "app" + unit.extension
				writeWorkspaceFile(t, root, sourcePath, source)
				program := "app" + unit.extension + ".exe"
				if runtime.GOOS == "windows" {
					std := "/std:c11"
					if unit.extension == ".cpp" {
						std = "/std:c++23"
					}
					runCXXCompiler(t, root, "cl", "/nologo", std, "/W4", "/WX", sourcePath, runtimeObject, "/Fe"+program)
				} else {
					compiler, std := "gcc", "-std=c11"
					if unit.extension == ".cpp" {
						compiler, std = "g++", "-std=c++23"
					}
					runCXXCompiler(t, root, compiler, std, "-Wall", "-Wextra", "-Werror", "-pedantic-errors", sourcePath, runtimeObject, "-o", program)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				command := exec.CommandContext(ctx, filepath.Join(root, program))
				var out, errOut bytes.Buffer
				command.Stdout, command.Stderr = &out, &errOut
				err := command.Run()
				deadlineErr := ctx.Err()
				cancel()
				if deadlineErr != nil {
					t.Fatal(deadlineErr)
				}
				got := result{stdout: out.String(), stderr: errOut.String()}
				var exit *exec.ExitError
				if errors.As(err, &exit) {
					got.code = exit.ExitCode()
				} else if err != nil {
					t.Fatal(err)
				}
				if got.code != fixture.want {
					t.Fatalf("%s run = %+v, want exit %d", unit.extension, got, fixture.want)
				}
				if unit.extension == ".c" {
					baseline = got
				} else if got != baseline {
					t.Fatalf("C++23 run = %+v, C11 run = %+v", got, baseline)
				}
			}
		})
	}
}

func cxxTrapStatus(t *testing.T, category string) int {
	t.Helper()
	code, ok := cbackend.TrapCode(category)
	if !ok {
		t.Fatalf("unknown trap category %s", category)
	}
	return cruntime.NativeTrapExitBase + int(code)
}

func runCXXCompiler(t *testing.T, dir, compiler string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, compiler, args...)
	command.Dir = dir
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", compiler, args, err, out)
	}
}
