// Package nativechecks checks the host matrix emitted by fairyc-candidate-c-native.
package nativechecks

import (
	"fmt"
	"runtime"
)

func Matrix(jobs, rows []map[string]any) error {
	compilers := []string{"msvc"}
	if runtime.GOOS == "linux" {
		compilers = []string{"gcc", "clang"}
	}
	expected := map[[3]string]bool{}
	for _, job := range jobs {
		for _, compiler := range compilers {
			for _, profile := range []string{"low", "optimized"} {
				expected[[3]string{job["name"].(string), compiler, profile}] = true
			}
		}
	}
	if len(expected) != len(rows) || len(rows) != 2*len(compilers)*len(jobs) {
		return fmt.Errorf("incomplete native results: %d rows for %d jobs", len(rows), len(jobs))
	}
	for _, row := range rows {
		name, _ := row["name"].(string)
		compiler, _ := row["compiler"].(string)
		profile, _ := row["profile"].(string)
		key := [3]string{name, compiler, profile}
		if !expected[key] || row["error"] != nil && row["error"] != "" {
			return fmt.Errorf("unexpected native observation %v: %v", key, row["error"])
		}
		delete(expected, key)
	}
	return nil
}
