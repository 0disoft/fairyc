package nativechecks

import (
	"runtime"
	"testing"
)

func TestMatrix(t *testing.T) {
	jobs := []map[string]any{{"name": "case"}}
	var rows []map[string]any
	for _, c := range []string{"gcc", "clang", "msvc"} {
		if (runtime.GOOS == "linux") == (c == "msvc") {
			continue
		}
		for _, p := range []string{"low", "optimized"} {
			rows = append(rows, map[string]any{"name": "case", "compiler": c, "profile": p})
		}
	}
	if e := Matrix(jobs, rows); e != nil {
		t.Fatal(e)
	}
	if Matrix(jobs, rows[:1]) == nil {
		t.Fatal("partial results")
	}
	rows[0] = rows[1]
	if Matrix(jobs, rows) == nil {
		t.Fatal("duplicate results")
	}
}
