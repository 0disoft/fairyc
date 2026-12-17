// Command verify exercises the public compiler and both generated images.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func digest(p string) string {
	b, e := os.ReadFile(p)
	check(e)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func stats(tokens, ids, numbers, total, first, firstIDs, firstNumbers int64) string {
	return fmt.Sprintf("tokens\t%d\nidentifiers\t%d\nnumbers\t%d\nsum\t%d\nfirst_tokens\t%d\nfirst_identifiers\t%d\nfirst_numbers\t%d\n", tokens, ids, numbers, total, first, firstIDs, firstNumbers)
}
func main() {
	if len(os.Args) != 2 {
		panic("supply compiler path")
	}
	root, e := os.Getwd()
	check(e)
	compiler, e := filepath.Abs(os.Args[1])
	check(e)
	image := filepath.Join(root, "build", "struct-vec-view")
	if runtime.GOOS == "windows" {
		image += ".exe"
	}
	var rows []map[string]any
	run := func(code int, expected, diag string, args ...string) map[string]any {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		b, err := cmd.Output()
		if cmd.ProcessState == nil {
			check(err)
		}
		out := strings.ReplaceAll(string(b), "\r\n", "\n")
		problem := strings.ReplaceAll(stderr.String(), "\r\n", "\n")
		row := map[string]any{"argv": args, "cwd": root, "stdout": out, "stderr": problem, "exit": cmd.ProcessState.ExitCode()}
		if !utf8.Valid(b) || !utf8.Valid(stderr.Bytes()) || cmd.ProcessState.ExitCode() != code || expected != "*" && out != expected || problem != diag {
			panic(fmt.Sprint(row))
		}
		rows = append(rows, row)
		return row
	}
	run(0, "*", "", compiler, "check")
	normal := stats(10, 3, 2, 4000000007, 6, 2, 1)
	for _, profile := range []string{"dev", "release"} {
		args := []string{compiler, "build", "--locked"}
		if profile == "release" {
			args = append(args, "--release")
		}
		built := run(0, "*", "", args...)
		hash := digest(image)
		built["imageSHA256"] = hash
		run(0, normal, "", append([]string{compiler, "run"}, args[2:]...)...)
		for _, tc := range []struct {
			args []string
			want string
		}{{nil, normal}, {[]string{""}, stats(0, 0, 0, 0, 0, 0, 0)}, {[]string{"x=7;"}, stats(4, 1, 1, 7, 4, 1, 1)}, {[]string{" \t x=7; other=9;"}, stats(8, 2, 2, 16, 4, 1, 1)}} {
			r := run(0, tc.want, "", append([]string{image}, tc.args...)...)
			r["profile"] = profile
			r["imageSHA256"] = hash
		}
		for _, input := range []string{"@", "9223372036854775808", strings.Repeat("+", 129)} {
			r := run(2, "", "invalid ASCII input, integer overflow, token limit or allocation failure\n", image, input)
			r["profile"] = profile
			r["imageSHA256"] = hash
		}
	}
	b, e := json.MarshalIndent(map[string]any{"schema": "fairyc.struct-view-portable-smoke/v1", "compilerSHA256": digest(compiler), "runs": rows}, "", "  ")
	check(e)
	check(os.WriteFile("build/verify-results.json", append(b, '\n'), 0644))
	fmt.Println("PASS: public CLI and 14 native outcomes; build/verify-results.json")
}
