// Run with go run verify.go --exe build/NAME.exe from a generated project.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func require(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}
func read(path string) string { data, err := os.ReadFile(path); check(err); return string(data) }
func write(path, text string) { check(os.WriteFile(path, []byte(text), 0600)) }
func main() {
	defer func() {
		if e := recover(); e != nil {
			json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": false, "error": fmt.Sprint(e)})
			os.Exit(1)
		}
	}()
	image := flag.String("exe", "", "built executable")
	flag.Parse()
	if *image == "" {
		for _, line := range strings.Split(read("fairy.toml"), "\n") {
			key, value, ok := strings.Cut(line, "=")
			if ok && strings.TrimSpace(key) == "name" {
				name, err := strconv.Unquote(strings.TrimSpace(value))
				check(err)
				*image = filepath.Join("build", name+".exe")
				break
			}
		}
	}
	dir, err := os.MkdirTemp("", "job-한글-")
	check(err)
	defer os.RemoveAll(dir)
	count := 0
	run := func(code int, args ...string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, *image, args...)
		var diag bytes.Buffer
		cmd.Stderr = &diag
		data, e := cmd.Output()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code || diag.Len() != 0 {
			panic(fmt.Sprintf("%q: %v %s %s", args, e, data, diag.String()))
		}
		count++
		return string(data)
	}
	for _, text := range []string{"", "hello", "한글 Ω", "quotes \" & spaces"} {
		expected := "입력: " + text
		if text == "" {
			expected = "내용을 입력하세요."
		}
		require(run(0, "--process", text) == expected+"\n", "process output")
	}
	require(run(1, "--unknown", "text") == "", "unknown argument")
	file := filepath.Join(dir, "입력 Ω.bin")
	block := []byte("abc\n")
	for i := range 256 {
		block = append(block, byte(i))
	}
	large := strings.Repeat(string(block), 4096)
	scan := func(data string, limit int) {
		write(file, data)
		args := []string{"--scan", file}
		code := 0
		if limit >= 0 {
			args = append(args, "--cancel-after", strconv.Itoa(limit))
			if limit <= len(data) {
				code = 2
			}
		}
		rows := strings.Split(strings.TrimSpace(run(code, args...)), "\n")
		done, ms, progress := 0, 0, false
		for i, line := range rows {
			var row struct {
				Event                                      string
				Done, Lines, Percent, ElapsedMs, ErrorCode int
				OK, Cancelled                              *bool
			}
			check(json.Unmarshal([]byte(line), &row))
			require(row.Done >= done && row.ElapsedMs >= ms, "progress regressed")
			done, ms = row.Done, row.ElapsedMs
			if i < len(rows)-1 {
				require(row.Percent < 100, "premature completion")
				progress = progress || row.Percent > 0
				continue
			}
			require(row.Event == "result" && *row.Cancelled == (code == 2) && *row.OK == (code == 0), "terminal state")
			require(done <= len(data) && row.Lines == strings.Count(data[:done], "\n"), "scan bytes")
			if code == 0 {
				require(done == len(data) && row.Percent == 100 && (len(data) <= 65536 || progress), "completion")
			} else {
				require(row.Percent < 100 && row.ErrorCode == 8, "cancel")
			}
		}
	}
	for _, data := range []string{"", "abc\n\n", large} {
		scan(data, -1)
	}
	for _, limit := range []int{0, 1, len(large), len(large) + 1} {
		scan(large, limit)
	}
	missing := strings.Split(strings.TrimSpace(run(1, "--scan", filepath.Join(dir, "missing.bin"))), "\n")
	var result struct{ ErrorCode int }
	check(json.Unmarshal([]byte(missing[len(missing)-1]), &result))
	require(result.ErrorCode == 2, "missing source")
	require(run(1, "--scan", file, "--cancel-after", "-1") == "", "negative threshold")
	before := count
	temps := func() map[string]string {
		found := map[string]string{}
		entries, err := os.ReadDir(dir)
		check(err)
		for _, entry := range entries {
			if ok, _ := filepath.Match("*.fairy-save-*.tmp", entry.Name()); ok {
				found[entry.Name()] = read(filepath.Join(dir, entry.Name()))
			}
		}
		return found
	}
	save := func(path, text string, problem int, options ...string) {
		old := temps()
		code := 0
		if problem != 0 {
			code = 1
		}
		if problem == 8 {
			code = 2
		}
		var reply map[string]any
		check(json.Unmarshal([]byte(run(code, append([]string{"--save", path, text}, options...)...)), &reply))
		require(len(reply) == 2 && reply["ok"] == (problem == 0) && reply["errorCode"] == float64(problem), "save status")
		require(maps.Equal(old, temps()), "save temporary files changed")
	}
	target := filepath.Join(dir, "결과 Ω.txt")
	for _, text := range []string{"한글 Ω\r\nresult", "replacement", ""} {
		save(target, text, 0)
		require(read(target) == text, "save output")
	}
	write(target, "old")
	save(target, "cancelled", 8, "--cancel-before-commit")
	require(read(target) == "old", "cancel overwrote file")
	absent := filepath.Join(dir, "absent.txt")
	save(absent, "cancelled", 8, "--cancel-before-commit")
	_, err = os.Stat(absent)
	require(os.IsNotExist(err), "cancel created file")
	folder := filepath.Join(dir, "missing")
	save(filepath.Join(folder, "result.txt"), "failed", 6)
	_, err = os.Stat(folder)
	require(os.IsNotExist(err), "missing folder created")
	check(os.Mkdir(folder, 0700))
	save(folder, "failed", 6)
	info, err := os.Stat(folder)
	check(err)
	require(info.IsDir(), "folder lost")
	collision := func(i int) string { return fmt.Sprintf("%s.fairy-save-%d.tmp", target, i) }
	for i := range 32 {
		write(collision(i), "unowned")
		if i == 0 {
			save(target, "after collision", 0)
			require(read(target) == "after collision", "collision")
		}
	}
	save(target, "exhausted", 6)
	require(read(target) == "after collision", "exhaustion")
	for i := range 32 {
		check(os.Remove(collision(i)))
	}
	source, alias := filepath.Join(dir, "source.bin"), filepath.Join(dir, "alias.bin")
	write(source, "original")
	save(source, "overwrite", 7, "--protect-source", source)
	require(read(source) == "original", "source lost")
	check(os.Link(source, alias))
	save(alias, "overwrite", 7, "--protect-source", source)
	require(read(source) == "original" && read(alias) == "original", "alias lost")
	save(target, "protected", 0, "--protect-source", source)
	require(read(source) == "original" && read(target) == "protected", "protected save")
	check(json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": true, "cliCases": count, "asyncCases": 9, "saveCases": count - before, "guiLaunched": false, "inputInjected": false}))
}
