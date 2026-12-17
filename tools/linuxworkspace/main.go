// Command linuxworkspace prepares an isolated source tree for the Linux candidate.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func read(path string) []byte { b, e := os.ReadFile(path); check(e); return b }
func main() {
	dest := flag.String("output", "", "new directory inside .cache")
	companion := flag.Bool("companion", false, "use the Fairy C GNU companion entry")
	flag.Parse()
	root, e := filepath.Abs(".cache")
	check(e)
	path, e := filepath.Abs(*dest)
	check(e)
	rel, e := filepath.Rel(root, path)
	check(e)
	if *dest == "" || !filepath.IsLocal(rel) || rel == "." {
		panic("output must be inside .cache")
	}
	check(os.MkdirAll(root, 0755))
	cache, e := os.OpenRoot(root)
	check(e)
	defer cache.Close()
	check(cache.MkdirAll(filepath.Dir(rel), 0755))
	check(cache.Mkdir(rel, 0755))
	const source = "examples/lexer_candidate"
	check(os.WriteFile(filepath.Join(path, "fairy.toml"), read(source+"/fairy.toml"), 0644))
	check(os.CopyFS(filepath.Join(path, "src"), os.DirFS(source+"/src")))
	edit := func(name string, transform func(string) string) {
		if !filepath.IsLocal(name) || filepath.Base(name) != name {
			panic("invalid module name")
		}
		p := filepath.Join(path, "src", name+".fy")
		s := strings.ReplaceAll(string(read(p)), "\r\n", "\n")
		check(os.WriteFile(p, []byte(transform(s)), 0644))
	}
	replace := func(s, old, next string, count int) string {
		if strings.Count(s, old) != count {
			panic("candidate boundary changed: " + old)
		}
		return strings.ReplaceAll(s, old, next)
	}
	swap := func(name, old, next string) { edit(name, func(s string) string { return replace(s, old, next, 1) }) }
	edit("main", func(s string) string {
		s = replace(s, "import file_cli as file_cli;", "import linux_file_cli as file_cli;", 1)
		if *companion {
			return "module main;\nimport linux_gnu_companion as companion;\n@effects(filesystem,console,environment,clock) fn i32 main(){return companion::run();}\n"
		}
		return s
	})
	if *companion {
		fmt.Println(path)
		return
	}
	var contracts map[string]map[string]string
	check(json.Unmarshal(read("tools/linux-candidate-contracts.json"), &contracts))
	for name, changes := range contracts {
		edit(name, func(s string) string {
			for old, next := range changes {
				if !strings.Contains(s, old) {
					panic(name + " missing " + old)
				}
				s = strings.ReplaceAll(s, old, next)
			}
			return s
		})
	}
	types := regexp.MustCompile(`\bfs::(FileError|FileKind|FileId|File|ReadDir|DirEntry|PathKind)\b`)
	const fs = "import std::fs as fs;"
	for _, name := range strings.Fields("project_directory project_source_catalog project_source_file project_source_set project_compiler_image_hash") {
		edit(name, func(s string) string {
			return types.ReplaceAllString(replace(s, fs, "import linux_workspace_fs as fs;", 1), "fs::Workspace${1}")
		})
	}
	edit("project_lock_write", func(s string) string {
		s = replace(s, fs, fs+"\nimport linux_workspace_fs as directory;", 1)
		for _, op := range []string{"read_dir_utf8", "close_dir", "path_kind"} {
			s = replace(s, "fs::"+op+"(", "directory::"+op+"(", 1)
		}
		return replace(s, "return .err(io(4,error));", "return .err(directory_io(4,error));", 2) + "\nfn Problem directory_io(u32 stage,directory::WorkspaceFileError error){var Problem p=fail(stage,error.status);p.os_code=error.os_code;p.completed=error.completed;return p;}\n"
	})
	swap("module_unit_c_sdk", "import module_unit_c_file as file_storage;", "import linux_c_file as file_storage;")
	const marker = `#define FY_CANDIDATE_PROJECT_HEADER_V1\n`
	swap("module_unit_c_emit", marker, marker+`/* fairyc.candidate-target/x86_64-linux-gnu/v1 */\n`)
	swap("project_test_cli", "import native_cli as native;", "import linux_test_cli as native;")
	swap("project_cache_disk", "import windows_rooted_file as rooted;\nimport windows_rooted_file as handles;", "import linux_cache_file as rooted;\nimport linux_rooted_file as handles;")
	swap("project_cache_environment", "import windows_host_paths as paths;", "import linux_host_paths as paths;")
	edit("project_cache_profile", func(s string) string {
		s = replace(s, "x86_64-windows-msvc", "x86_64-linux-gnu", 2)
		return replace(s, ";llp64;microsoft-x64;msvc-x64-llp64;microsoft-x64;coff-x86-64;windows-x64-pdata-xdata", ";lp64;sysv-amd64;sysv-amd64-lp64;sysv-amd64;elf64;dwarf-cfi", 1)
	})
	for _, name := range []string{"project_edit_cli", "project_edit_preview", "project_edit_snapshot"} {
		swap(name, "import windows_rooted_file as host;", "import linux_rooted_file as host;")
		if name != "project_edit_preview" {
			swap(name, "import project_remote_fs as files;", "import linux_edit_fs as files;")
		}
	}
	swap("project_edit_cli", "import project_edit_apply as applying;", "import linux_edit_apply as applying;")
	fmt.Println(path)
}
