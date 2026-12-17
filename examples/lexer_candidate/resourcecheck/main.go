// Command resourcecheck runs the historical resource HIR admission suites against explicit candidate images.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type object = map[string]any
type suite struct {
	Unit                      int
	Schema, ExecutionBoundary string
	Tests                     []struct {
		Name, Source string
		Expected     json.RawMessage
		Rejected     bool
	}
}

//go:embed cases/*.json
var files embed.FS

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, v any) {
	if !ok {
		panic(fmt.Sprint(v))
	}
}
func hash(path string) string {
	b, e := os.ReadFile(path)
	check(e)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func number(s string) int { v, e := strconv.Atoi(s); check(e); return v }
func hir(text string, data []byte, fact json.RawMessage) {
	require(strings.HasPrefix(text, "fairyc.resource-hir/v1\n"), text)
	var fields map[string][2]int
	check(json.Unmarshal(fact, &fields))
	found := map[string]bool{}
	resource := false
	for _, line := range strings.Split(text, "\n") {
		f := strings.Split(line, "\t")
		switch f[0] {
		case "O":
			if id := number(f[1]); id >= 98304 && id <= 98815 {
				require(len(f) == 4 && f[2] == "0" && f[3] == "1", line)
				resource = true
			}
		case "D":
			name := string(data[number(f[4]):number(f[5])])
			if want, ok := fields[name]; ok {
				require([2]int{number(f[len(f)-2]), number(f[len(f)-1])} == want, line)
				found[name] = true
			}
		}
	}
	require(resource && len(found) == len(fields), text)
}
func main() {
	require(len(os.Args) > 1, "expected suite --images FILE... --receipt FILE")
	b, e := files.ReadFile("cases/" + os.Args[1] + ".json")
	check(e)
	var s suite
	var runner string
	native := b[0] == '['
	if !native {
		check(json.Unmarshal(b, &s))
	}
	var dest string
	var images []string
	for a := os.Args[2:]; len(a) > 0; {
		switch a[0] {
		case "--images":
			a = a[1:]
			for len(a) > 0 && !strings.HasPrefix(a[0], "--") {
				p, e := filepath.Abs(a[0])
				check(e)
				images = append(images, p)
				a = a[1:]
			}
		case "--native-runner":
			runner, e = filepath.Abs(a[1])
			check(e)
			a = a[2:]
		case "--receipt":
			dest, e = filepath.Abs(a[1])
			check(e)
			a = a[2:]
		default:
			panic(a[0])
		}
	}
	require(dest != "" && len(images) > 0, "missing destination or images")
	check(os.MkdirAll(filepath.Dir(dest), 0755))
	root, e := os.Getwd()
	check(e)
	if _, e = os.Stat("examples/lexer_candidate/src"); e == nil {
		root = filepath.Join(root, "examples/lexer_candidate")
	}
	paths, e := filepath.Glob(filepath.Join(root, "src/*.fy"))
	check(e)
	require(len(paths) > 0, "missing candidate sources")
	var sources, binaries []object
	for _, p := range paths {
		sources = append(sources, object{"path": filepath.Join("src", filepath.Base(p)), "sha256": hash(p)})
	}
	for _, p := range images {
		binaries = append(binaries, object{"path": p, "sha256": hash(p)})
	}
	if native {
		require(runner != "", "expected --native-runner")
		lifetime(root, dest, runner, images, binaries, sources, b, number(os.Args[1]))
		return
	}
	rows, fixtures := []object{}, []object{}
	passed := false
	defer func() {
		report := object{"schema": s.Schema, "unit": s.Unit, "passed": passed, "images": binaries, "fixtures": fixtures, "cli": rows, "sources": sources, "executionBoundary": s.ExecutionBoundary}
		raw, e := json.MarshalIndent(report, "", "  ")
		check(e)
		check(os.WriteFile(dest, append(raw, '\n'), 0644))
	}()
	for _, tc := range s.Tests {
		path := filepath.Join(filepath.Dir(dest), tc.Name+".fy")
		data := []byte("module main;" + tc.Source)
		check(os.WriteFile(path, data, 0600))
		digest := hash(path)
		fixtures = append(fixtures, object{"name": tc.Name, "inputHex": fmt.Sprintf("%x", data), "sha256": digest, "rejected": tc.Rejected, "expected": tc.Expected})
		if s.Unit == 21 {
			fixtures[len(fixtures)-1] = object{"name": tc.Name, "inputHex": fmt.Sprintf("%x", data), "sha256": digest, "diagnostic": tc.Expected}
		}
		var prev, problem string
		if tc.Rejected {
			check(json.Unmarshal(tc.Expected, &problem))
		}
		for _, image := range images {
			for _, mode := range []string{"--check-types-file", "--hir-file", "--mir-file", "--c-file"} {
				if s.Unit == 21 && tc.Rejected && mode != "--check-types-file" {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
				cmd := exec.CommandContext(ctx, image, mode, path)
				cmd.Dir = root
				var diag bytes.Buffer
				cmd.Stderr = &diag
				out, err := cmd.Output()
				cancel()
				if cmd.ProcessState == nil {
					check(err)
				}
				stdout, stderr := strings.ReplaceAll(string(out), "\r\n", "\n"), strings.ReplaceAll(diag.String(), "\r\n", "\n")
				code := cmd.ProcessState.ExitCode()
				row := object{"argv": cmd.Args, "cwd": root, "exit": code, "stdout": stdout, "stderr": stderr}
				rows = append(rows, row)
				if s.Unit == 21 {
					if !tc.Rejected && mode == "--check-types-file" {
						require(code == 0 && stdout == "types ok\n" && stderr == "", row)
					} else {
						require(code == 2 && stdout == "" && stderr != "" && strings.Contains(stderr, problem), row)
					}
					require(hash(path) == digest, path)
					continue
				}
				if tc.Rejected || mode == "--mir-file" || mode == "--c-file" {
					require(code == 2 && stdout == "" && stderr != "", row)
					if tc.Rejected {
						require(strings.Contains(stderr, problem), row)
						if s.Unit >= 18 {
							require(strings.Contains(stderr, "  move: "), row)
						}
						if s.Unit == 20 && problem == "E1105" {
							require(strings.Contains(stderr, "  loop-header: "), row)
						}
					} else {
						require(strings.Contains(stderr, "unsupported") || strings.Contains(stderr, "invalid"), row)
					}
				} else {
					require(code == 0 && stdout != "" && stderr == "", row)
					if mode == "--hir-file" {
						hir(stdout, data, tc.Expected)
						require(prev == "" || prev == stdout, row)
						prev = stdout
					}
				}
			}
		}
		require(hash(path) == digest, path)
	}
	passed = true
	fmt.Printf("PASS resource HIR: %d fixtures, %d CLI observations\n", len(fixtures), len(rows))
}
