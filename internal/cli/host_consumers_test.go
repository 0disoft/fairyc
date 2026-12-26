//go:build amd64 && (linux || windows)

package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/hostlibrary"
)

func TestHostOffsetConsumers(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Fairy C 게임")
	if err := os.CopyFS(root, os.DirFS("testdata/host-offset")); err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args string, want int) string {
		t.Helper()
		code, out, msg := runForTest(strings.Fields(args), root)
		if code != want {
			t.Fatalf("%s: %d %s %s", args, code, out, msg)
		}
		if code != 0 {
			return msg
		}
		return out
	}
	const prepare = "prepare --host-library --strict-abi --all"
	win := runtime.GOOS == "windows"
	artifact := "build/liboffset.so"
	var tc cdriver.WindowsHostToolchain
	if win {
		artifact = "build/offset.zip"
		var err error
		tc, err = cdriver.ResolveWindowsHostMSVC()
		if err != nil {
			t.Fatal(err)
		}
	}
	const cmd = "build-lib --host-library --strict-abi --locked --output "
	build := cmd + artifact + " --explain-build --json"
	var prep preparationReport
	if err := json.Unmarshal([]byte(run(prepare+" --json", 0)), &prep); err != nil || len(prep.Native) != 2 || prep.Native[0].Key != hostlibrary.Key(false) || prep.Native[1].Key != hostlibrary.Key(true) {
		t.Fatal(err, prep)
	}
	lock := read("fairy.lock")
	var review hostlibrary.Review
	if err := json.Unmarshal([]byte(run("prepare --host-library --review-abi --json", 0)), &review); err != nil || len(review.Functions) != 2 || review.Target+"/host-development" != hostlibrary.Key(false) {
		t.Fatal(err, review)
	}
	for i, name := range []string{"fairy_answer", "offset"} {
		f := review.Functions[i]
		if f.Symbol != name || f.Convention != "C" || len(f.Params) != 1 || f.Params[0] != "i32" || f.Result != "i32" {
			t.Fatal(f)
		}
	}
	if win {
		run(build+" --cache", ExitInvalidInvocation)
		run(cmd+"build/bad.so", ExitInvalidInvocation)
	}
	var first string
	for _, mode := range []string{"", " --release"} {
		var report hostBuildReport
		if err := json.Unmarshal([]byte(run(build+mode, 0)), &report); err != nil || report.Status != "published" || report.Link.Calls != 1 || report.Compile.Calls != 2 || report.Preprocess.Calls != 2 || report.Cache != nil || len(report.Image) != 64 || report.Lock == first {
			t.Fatal(err, report)
		}
		first = report.Lock
		if fmt.Sprintf("%x", sha256.Sum256(read(artifact))) != report.Image {
			t.Fatal("published digest mismatch")
		}
		if win {
			data := read(artifact)
			z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil || len(z.File) != 3 {
				t.Fatal(err)
			}
			for i, name := range []string{"fairyc_exports.dll", "fairyc_exports.lib", "fairyc_exports.h"} {
				if z.File[i].Name != name {
					t.Fatal(z.File[i].Name)
				}
				f, err := z.File[i].Open()
				if err != nil {
					t.Fatal(err)
				}
				b, err := io.ReadAll(f)
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
				write(name, b)
			}
		}
		execute := func(name string, args ...string) string {
			t.Helper()
			c := exec.Command(name, args...)
			c.Dir = root
			if win {
				c.Env = tc.Environment
			}
			out, err := c.CombinedOutput()
			if err != nil {
				t.Fatal(name, args, err, string(out))
			}
			return strings.TrimSpace(string(out))
		}
		for _, cpp := range []bool{false, true} {
			if win {
				lang := "/TC"
				if cpp {
					lang = "/TP"
				}
				execute(tc.Path, "/nologo", lang, "consumer.c", "/Fe:consumer.exe", "/link", "fairyc_exports.lib")
			} else {
				compiler, lang := "gcc", "c"
				if cpp {
					compiler, lang = "g++", "c++"
					if _, err := exec.LookPath(compiler); err != nil {
						compiler = "clang++"
					}
				}
				execute(compiler, "-x", lang, "-c", "consumer.c", "-o", "consumer.o")
				execute("gcc", "consumer.o", artifact, "-ldl", "-o", "consumer.exe")
			}
			out := execute(filepath.Join(root, "consumer.exe"))
			if out != "42 -2147483646 2147483647 -1" {
				t.Fatal(out)
			}
			t.Logf("target=%s release=%t cpp=%t image=%s result=%s", report.Plan.Target, report.Plan.Release, cpp, report.Image, out)
		}
	}
	original := read(artifact)
	write("host/host.c", []byte("extern int missing(int); int offset(int x){return missing(x);}"))
	for _, args := range []string{build, prepare} {
		if msg := run(args, ExitBuildFailure); !strings.Contains(msg, "missing") {
			t.Fatal(msg)
		}
		if !bytes.Equal(lock, read("fairy.lock")) || !bytes.Equal(original, read(artifact)) {
			t.Fatal("failed link changed published files")
		}
	}
}
