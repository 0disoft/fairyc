package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

func rejections(root, compiler string) {
	p := filepath.Join(root, "src/main.fy")
	orig := read(p)
	defer write(p, orig)
	prefix := orig + `
@effects(filesystem)
fn void close_db(sqlite::Database db) {}

@effects(filesystem)
fn Result<i32, i32> invalid_owner() {
    let db = sqlite::open()?;
`
	for _, tc := range []struct{ action, code, a, b string }{{"let stmt = db.prepare()?;", "E1110", "dependent", "owner"}, {"close_db(db);", "E1101", "declaration", "move"}} {
		text := prefix + "    " + tc.action + "\n    close_db(db);\n    return .ok(0);\n}\n"
		write(p, text)
		out, _ := run(root, 3, compiler, "check", "--json")
		var result struct {
			Diagnostics []struct {
				Code     string
				Location struct {
					Path               string
					StartByte, EndByte int
				}
				Related []struct{ Role string }
			}
		}
		check(json.Unmarshal([]byte(out), &result))
		require(len(result.Diagnostics) == 1, out)
		d := result.Diagnostics[0]
		offset := strings.LastIndex(text, "close_db(db)") + len("close_db(")
		require(d.Code == tc.code && d.Location.Path == "src/main.fy" && d.Location.StartByte == offset && d.Location.EndByte == offset+2 && len(d.Related) == 2 && d.Related[0].Role == tc.a && d.Related[1].Role == tc.b, out)
		fmt.Println(tc.code, "rejected", tc.action)
	}
}
func scan(dir, exe, name string, n int, msg string) {
	arg, status, expected := "files", 0, "lines=3 matches=2\n"
	if name == "early return" {
		arg = "missing"
	}
	if msg != "" {
		status = 1
		expected = ""
	}
	out, diag := run(dir, status, exe, arg)
	var events, errors []string
	for _, line := range strings.Split(strings.TrimSuffix(diag, "\n"), "\n") {
		if event, ok := strings.CutPrefix(line, "trace "); ok {
			events = append(events, event)
		} else {
			errors = append(errors, line)
		}
	}
	want := []string{"open"}
	for i := 1; i <= n; i++ {
		want = append(want, fmt.Sprintf("prepare-%d", i))
		if i > 4 {
			want = append(want, fmt.Sprintf("finalize-%d", i))
		}
	}
	for i := 1; i <= min(4, n); i++ {
		want = append(want, fmt.Sprintf("finalize-%d", i))
	}
	want = append(want, "close")
	require(slices.Equal(events, want) && strings.Join(errors, "\n") == msg && out == expected, name+" "+diag)
	fmt.Println(name, strings.Join(events, " "))
}
func exercise(dir, exe string) {
	mkdir(filepath.Join(dir, "files"))
	sample := filepath.Join(dir, "files/A's.txt")
	write(sample, strings.Repeat("x", 4094)+"error error\nOK\nerror")
	scan(dir, exe, "success", 6, "")
	before, old := rows(dir), stamps(dir)
	require(slices.Equal(before, []row{{"files/A's.txt", 3, 2}}) && len(old) == 1 && old["files/A's.txt"] != "", before)
	unchanged := func() {
		require(slices.Equal(rows(dir), before) && maps.Equal(stamps(dir), old), "index or stamp changed")
	}
	scan(dir, exe, "early return", 4, "sqlite-index: cannot open directory")
	unchanged()
	sql(dir, reject)
	write(sample, "clean\n")
	scan(dir, exe, "insert failure", 4, "sqlite-index: insertion failed")
	unchanged()
	partial := filepath.Join(dir, "partial")
	mkdir(partial)
	sql(partial, "CREATE TABLE file_index(path TEXT PRIMARY KEY)")
	scan(partial, exe, "prepare failure", 2, "sqlite-index: cannot prepare insertion")
	blocked := filepath.Join(dir, "blocked")
	mkdir(filepath.Join(blocked, "index.sqlite3"))
	scan(blocked, exe, "open failure", 0, "sqlite-index: cannot open database")
}
