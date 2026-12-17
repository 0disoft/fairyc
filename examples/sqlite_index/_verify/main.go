// Command verify uses the same system SQLite as the Fairy C example.
package main

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>
*/
import "C"
import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, detail any) {
	if !ok {
		panic(fmt.Sprint(detail))
	}
}
func read(p string) string { b, e := os.ReadFile(p); check(e); return string(b) }
func write(p, s string)    { check(os.WriteFile(p, []byte(s), 0600)) }
func mkdir(p string)       { check(os.MkdirAll(p, 0700)) }
func sql(dir, query string) [][]string {
	var db *C.sqlite3
	path := C.CString(filepath.Join(dir, "index.sqlite3"))
	defer C.free(unsafe.Pointer(path))
	rc := C.sqlite3_open(path, &db)
	defer C.sqlite3_close(db)
	require(rc == C.SQLITE_OK, "sqlite open")
	q := C.CString(query)
	defer C.free(unsafe.Pointer(q))
	var stmt *C.sqlite3_stmt
	rc = C.sqlite3_prepare_v2(db, q, -1, &stmt, nil)
	require(rc == C.SQLITE_OK, C.GoString(C.sqlite3_errmsg(db)))
	defer C.sqlite3_finalize(stmt)
	var rows [][]string
	for {
		rc = C.sqlite3_step(stmt)
		if rc == C.SQLITE_DONE {
			return rows
		}
		require(rc == C.SQLITE_ROW, C.GoString(C.sqlite3_errmsg(db)))
		row := make([]string, int(C.sqlite3_column_count(stmt)))
		for i := range row {
			row[i] = C.GoString((*C.char)(unsafe.Pointer(C.sqlite3_column_text(stmt, C.int(i)))))
		}
		rows = append(rows, row)
	}
}

type row struct {
	Path    string `json:"path"`
	Lines   int    `json:"lines"`
	Matches int    `json:"matches"`
}

func rows(dir string) []row {
	var result []row
	for _, r := range sql(dir, "SELECT path,lines,matches FROM file_index ORDER BY path") {
		n, e := strconv.Atoi(r[1])
		check(e)
		m, e := strconv.Atoi(r[2])
		check(e)
		result = append(result, row{r[0], n, m})
	}
	return result
}
func stamps(dir string) map[string]string {
	m := map[string]string{}
	for _, pair := range sql(dir, "SELECT path,stamp FROM file_stamp") {
		m[pair[0]] = pair[1]
	}
	return m
}
func run(dir string, code int, exe string, args ...string) (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	var diag bytes.Buffer
	cmd.Stderr = &diag
	data, e := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
		panic(fmt.Sprintf("%v %v %s %s", args, e, data, diag.String()))
	}
	return string(data), diag.String()
}
func rollback(exe string) {
	dir, e := os.MkdirTemp("", "rollback-")
	check(e)
	defer os.RemoveAll(dir)
	files := filepath.Join(dir, "files")
	mkdir(files)
	changed := filepath.Join(files, "changed")
	removed := filepath.Join(files, "removed")
	write(changed, "clean\n")
	write(removed, "error\n")
	run(dir, 0, exe, "files")
	before, old := rows(dir), stamps(dir)
	require(slices.Equal(before, []row{{"files/changed", 1, 0}, {"files/removed", 1, 1}}) && len(old) == 2 && old["files/changed"] != "" && old["files/removed"] != "", before)
	sql(dir, `
                CREATE TRIGGER reject_prune BEFORE DELETE ON file_stamp
                WHEN OLD.path = 'files/removed'
                  AND NOT EXISTS (SELECT 1 FROM file_index WHERE path = OLD.path)
                  AND EXISTS (SELECT 1 FROM file_index JOIN file_stamp USING(path)
                              WHERE path = 'files/new')
                  AND EXISTS (SELECT 1 FROM file_index WHERE path = 'files/changed' AND matches = 2)
                BEGIN SELECT RAISE(ABORT, 'late failure'); END
`)
	check(os.Remove(removed))
	write(changed, "error\nerror\n")
	write(filepath.Join(files, "new"), "clean\n")
	out, diag := run(dir, 1, exe, "files")
	require(out == "" && diag == "sqlite-index: commit failed\n", out+diag)
	require(slices.Equal(before, rows(dir)) && maps.Equal(old, stamps(dir)), "partial rows after late failure")
	sql(dir, "DROP TRIGGER reject_prune")
	out, _ = run(dir, 0, exe, "files")
	now := stamps(dir)
	require(out == "lines=3 matches=2\n" && slices.Equal(rows(dir), []row{{"files/changed", 2, 2}, {"files/new", 1, 0}}) && len(now) == 2 && now["files/new"] != "" && now["files/changed"] != "" && now["files/changed"] != old["files/changed"], "retry failed")
}

const reject = "CREATE TRIGGER reject BEFORE INSERT ON file_index BEGIN SELECT RAISE(ABORT, 'test failure'); END"

func main() {
	kernels := flag.Bool("kernels", false, "language 22 kernels")
	backend := flag.String("backend", "c", "c or native")
	ownership := flag.Bool("ownership", false, "trace SQLite lifetimes")
	flag.Parse()
	require(*backend == "c" || *backend == "native", "invalid backend")
	require(!*ownership || !*kernels, "ownership trace uses the original example")
	compiler := os.Getenv("FAIRYC")
	if compiler == "" {
		compiler = "fairyc"
	}
	compiler, e := exec.LookPath(compiler)
	check(e)
	compiler, e = filepath.Abs(compiler)
	check(e)
	root, e := os.MkdirTemp("", "verify-index-")
	check(e)
	defer os.RemoveAll(root)
	example := "."
	if *kernels {
		example = "language22"
	}
	file := func(p string) string { return filepath.Join(root, p) }
	for _, p := range []string{"fairy.toml", "fairy.lock"} {
		write(file(p), read(filepath.Join(example, p)))
	}
	write(file("fairy.linux.json"), read("fairy.linux.json"))
	check(os.CopyFS(file("native"), os.DirFS("native")))
	check(os.CopyFS(file("src"), os.DirFS(filepath.Join(example, "src"))))
	cli := func(args ...string) string { out, _ := run(root, 0, compiler, args...); return out }
	if *kernels {
		write(file("handles.json"), read("handles.json"))
		bindings := cli("bind", "native/sqlite_adapter.h", "--contracts", "handles.json")
		require(strings.Contains(read(file("src/sqlite.fy")), bindings), "binding drift")
	}
	cli("check", "--locked")
	if *ownership {
		rejections(root, compiler)
		write(file("native/trace_sqlite.h"), read("trace_sqlite.h"))
		p := file("native/sqlite_adapter.c")
		write(p, strings.Replace(read(p), "#include <sqlite3.h>", `#include "trace_sqlite.h"`, 1))
	}
	cli("prepare", "--all")
	if !*ownership {
		report := cli("ffi-check", "sqlite", "--header", "native/sqlite_adapter.h", "--ownership-report")
		require(strings.Contains(report, "cleanup Statement.handle verified") && strings.Contains(report, "Database.handle conditional"), report)
		line := 76
		if *kernels {
			line = 0
			for i, s := range strings.Split(read(file("src/main.fy")), "\n") {
				if strings.Contains(s, "code: i32 = scan_entries") {
					line = i + 1
					break
				}
			}
		}
		trace := cli("explain", "ownership", fmt.Sprintf("src/main.fy:%d", line))
		require(strings.Contains(trace, "depends on db") && strings.Contains(trace, "cleanup edge"), trace)
	}
	sample := file("files/A's.txt")
	mkdir(file("files/nested"))
	size := 4094
	if *kernels {
		size = 65534
	}
	write(sample, strings.Repeat("a", size)+"error error\nOK\nerror")
	write(file("files/empty"), "")
	check(os.Symlink(sample, file("files/link")))
	expected := []row{{"files/A's.txt", 3, 2}, {"files/empty", 0, 0}}
	exe := file("build/sqlite-index")
	invoke := func(args ...string) string { out, _ := run(root, 0, exe, args...); return out }
	for _, profile := range []string{"development", "release"} {
		args := []string{"build", "--locked", "--backend", *backend}
		if profile == "release" {
			args = append(args, "--release")
		}
		cli(args...)
		if *ownership {
			exercise(file(profile), exe)
			continue
		}
		if *kernels {
			require(invoke("--count", sample, "ErRoR") == "lines=3 matches=2\n", "cross-chunk match")
		}
		rollback(exe)
		require(invoke("files") == "lines=3 matches=2\n" && slices.Equal(rows(root), expected), "initial rows")
		run(root, 1, exe, "missing")
		require(slices.Equal(rows(root), expected), "lost rows")
	}
	if *ownership {
		return
	}
	nested := file("files/nested/é.txt")
	write(nested, "error\n")
	indexed := append(slices.Clone(expected), row{"files/nested/é.txt", 1, 1})
	verify := func() {
		require(invoke("files") == "lines=4 matches=3\n" && slices.Equal(rows(root), indexed), "nested scan")
	}
	verify()
	var found row
	check(json.Unmarshal([]byte(invoke("--find", "A's")), &found))
	require(found == expected[0] && invoke("--find", "%") == "", "literal search")
	z, e := gzip.NewReader(strings.NewReader(invoke("--export")))
	check(e)
	dec := json.NewDecoder(z)
	for _, want := range indexed {
		var got row
		check(dec.Decode(&got))
		require(got == want, got)
	}
	require(dec.Decode(&found) == io.EOF, "extra gzip rows")
	check(z.Close())
	sql(root, reject)
	verify()
	check(os.Remove(sample))
	write(nested, "clean\n")
	run(root, 1, exe, "files")
	require(slices.Equal(rows(root), indexed), "insert rollback")
	sql(root, "DROP TRIGGER reject")
	invoke("files")
	require(slices.Equal(rows(root), []row{expected[1], {"files/nested/é.txt", 1, 0}}), "updated rows")
	check(os.Remove(nested))
	invoke("files")
	require(slices.Equal(rows(root), expected[1:]), "stale rows")
	fmt.Println("PASS SQLite index, rollback, ownership, incremental refresh, search and gzip")
}
