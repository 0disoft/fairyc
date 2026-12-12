package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLockedModuleReuse(t *testing.T) {
	for _, name := range []string{"file_search", "sqlite_resource"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
			var root, exe, path, old, next string
			if name == "sqlite_resource" {
				if os.Getenv("FAIRYC_TEST_SQLITE") != "1" {
					t.Skip("requires SQLite development files")
				}
				root = sqliteFixture(t)
				exe, path, old, next = "sqlite-resource", "src/main.fy", "err(50)", "err(51)"
			} else {
				root = t.TempDir()
				fixture := filepath.Join("..", "..", "examples", name)
				for _, file := range []string{"fairy.toml", "sample.txt", "src/main.fy", "src/search.fy"} {
					writeWorkspaceFile(t, root, file, string(readSourceFixture(t, fixture, file)))
				}
				exe, path, old, next = "file-search", "src/search.fy", "101, 114, 114, 111, 114", "114, 101, 116, 114, 121"
			}
			build := func() cacheExplanation {
				t.Helper()
				code, _, diag := runForTest([]string{"build", "--locked", "--cache", "--explain-cache"}, root)
				var report cacheExplanation
				if code != 0 || json.Unmarshal([]byte(diag), &report) != nil {
					t.Fatal(code, diag)
				}
				return report
			}
			prepareNativeProfile(t, root)
			// Keep the small-workspace direct build fast until the user warms the check cache.
			if code, _, diag := runForTest([]string{"check", "--locked", "--cache"}, root); code != 0 {
				t.Fatal(diag)
			}
			build()
			source := string(readSourceFixture(t, root, path))
			writeWorkspaceFile(t, root, path, strings.Replace(source, old, next, 1))
			prepareNativeProfile(t, root)
			if r := build(); r.MIR != "partial-hit" || r.Packages == nil || r.Packages.ModulesReused != 1 {
				t.Fatalf("%+v %+v", r, r.Packages)
			}
			image := filepath.Join(root, "build", exe)
			cmd := exec.Command(image)
			if name == "file_search" {
				cmd.Args = append(cmd.Args, "sample.txt")
			}
			cmd.Dir = root
			out, err := cmd.CombinedOutput()
			if err != nil || name == "file_search" && string(out) != "lines=4 matches=1\n" || name == "sqlite_resource" && strings.Count(string(out), " ok\n") != 7 {
				t.Fatal(err, string(out))
			}
			if err := os.Remove(image); err != nil {
				t.Fatal(err)
			}
			if r := build(); name == "sqlite_resource" && r.MIR != "all-hit" {
				t.Fatal(r)
			}
		})
	}
}

func TestLockedSpecializationReuse(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	const src = "module main; import answer as answer; fn i32 main(){ return answer::value<i32>(0); }"
	root := writeWorkspaceSessionFixture(t, src)
	writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", "module answer; pub fn T value<T>(T x){return x;}")
	prepareNativeProfile(t, root)
	if code, _, diag := runForTest([]string{"check", "--locked", "--cache"}, root); code != 0 {
		t.Fatal(diag)
	}
	writeWorkspaceFile(t, root, "src/main.fy", strings.Replace(src, "return", "let bool b=answer::value<bool>(true); return", 1))
	prepareNativeProfile(t, root)
	for _, want := range []string{"partial-hit", "all-hit"} {
		code, _, diag := runForTest([]string{"build", "--locked", "--cache", "--explain-cache"}, root)
		var report cacheExplanation
		if code != 0 || json.Unmarshal([]byte(diag), &report) != nil || report.MIR != want || report.Packages == nil || len(report.Packages.Specializations) != 2 || report.Packages.SpecializationsLowered+report.Packages.SpecializationsReused != 2 || want == "partial-hit" && report.Packages.SpecializationsReused != 1 {
			t.Fatal(code, diag)
		}
		image := filepath.Join(root, "build", "app")
		if err := exec.Command(image).Run(); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(image); err != nil {
			t.Fatal(err)
		}
	}
}
