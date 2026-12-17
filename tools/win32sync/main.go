// Command win32sync installs or compares the vendored Win32 modules.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func normalized(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
func main() {
	verify := flag.Bool("check", false, "only compare snapshots")
	module := flag.String("module", "", "jobs or ui; defaults to both")
	flag.Parse()
	if *module != "" && *module != "ui" && *module != "jobs" {
		panic("invalid module")
	}
	var stale []string
	for _, m := range []string{"ui", "jobs"} {
		if *module != "" && m != *module {
			continue
		}
		base := "modules/win32_" + m
		for _, sub := range []string{"src", "native", "tests"} {
			check(filepath.WalkDir(filepath.Join(base, sub), func(p string, d fs.DirEntry, e error) error {
				if e != nil || d.IsDir() {
					return e
				}
				rel, e := filepath.Rel(base, p)
				if e != nil {
					return e
				}
				dest := filepath.Join("examples/win32_hash", rel)
				data, e := os.ReadFile(p)
				if e != nil {
					return e
				}
				if *verify {
					b, e := os.ReadFile(dest)
					if e != nil || !bytes.Equal(normalized(data), normalized(b)) {
						stale = append(stale, p)
					}
					return nil
				}
				if e = os.MkdirAll(filepath.Dir(dest), 0755); e != nil {
					return e
				}
				return os.WriteFile(dest, normalized(data), 0644)
			}))
		}
	}
	if len(stale) > 0 {
		fmt.Fprintln(os.Stderr, "stale snapshots:", strings.Join(stale, ", "))
		os.Exit(1)
	}
	fmt.Println("Win32 snapshots match canonical sources")
}
