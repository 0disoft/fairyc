package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type hook struct {
	before, after  string
	matches, limit int
}

func gateSources(mode string) (string, []byte) {
	file, stub := "reader", "delayed_reader"
	var items []hook
	switch mode {
	case "slow-io":
		items = []hook{{"value->file = CreateFileW(", "value->file = delayed_open(", 2, 1}, {"ReadFile(value->file,", "delayed_read(value->file,", 1, 1}, {"GetFileInformationByHandleEx(file, FileIdInfo,", "delayed_metadata(file, FileIdInfo,", 1, 1}}
	case "source-changes":
		stub = "changing_reader"
		items = []hook{{"GENERIC_READ, FILE_SHARE_READ, NULL", "GENERIC_READ, change_share(value->path), NULL", 2, 2}, {"ReadFile(value->file,", "change_read(value->file,", 1, 1}, {"if (ended) {", "if (ended) {\n            if (!change_gate(value->path, L\"eof\")) { goto failed; }", 1, 1}, {"if (refresh && result.phase != 4) {", "if (refresh && result.phase != 4) {\n        if (refresh == 1 && !change_gate(value->path, L\"cli\")) { result.phase = 4; result.error = GetLastError(); memcpy(output, &result, sizeof(result)); return; }", 1, 1}}
	case "slow-save":
		file, stub = "writer", "delayed_writer"
		for _, k := range []string{"check", "create", "write"} {
			prefix := "static BOOL writer_" + k + "(writer *value) {"
			items = append(items, hook{prefix, prefix + "\n    if (!delayed_save_gate(value->target, L\"" + k + "\")) { return FALSE; }", 1, 1})
		}
		items = append(items, hook{"ok = FlushFileBuffers(value->file);", `ok = delayed_save_gate(value->target, L"flush") && FlushFileBuffers(value->file);`, 1, 1}, hook{"ok = SetFileInformationByHandle(value->file, FileRenameInfo, rename, capacity);", `ok = delayed_save_gate(value->target, L"publish") && SetFileInformationByHandle(value->file, FileRenameInfo, rename, capacity);`, 1, 1}, hook{"if (!CloseHandle(value->file))", `if (!(delayed_save_gate(value->target, L"cleanup") && CloseHandle(value->file)))`, 1, 1})
	default:
		panic("expected slow-io, slow-save or source-changes")
	}
	name := "native/" + file + ".c"
	text := string(read(name))
	for _, h := range items {
		require(strings.Count(text, h.before) == h.matches, "test transport changed: "+h.before)
		text = strings.Replace(text, h.before, h.after, h.limit)
	}
	return name, []byte(string(read("testing/"+stub+".c")) + "\n" + text)
}
func gateBuild(compiler, mode, output string) obj {
	require(compiler != "" && output != "", "expected --compiler and --output")
	root := temp()
	defer os.RemoveAll(root)
	copyExample(root, ".", []string{"src", "native"}, []string{"fairy.toml", "fairy.windows.json"})
	name, data := gateSources(mode)
	save(filepath.Join(root, name), data)
	command(root, 300, abs(compiler), "check")
	command(root, 300, abs(compiler), "build", "--locked", "--release")
	check(os.MkdirAll(filepath.Dir(output), 0755))
	check(os.Rename(filepath.Join(root, "build/win32-hash.exe"), output))
	return obj{"ok": true, "gate": mode, "image": abs(output)}
}
func gateTest(compiler, mode, retain string) obj {
	require(runGUI != nil, "requires Windows AMD64")
	root := temp()
	defer os.RemoveAll(root)
	image := filepath.Join(root, "build/win32-hash.exe")
	gateBuild(compiler, mode, image)
	if retain != "" {
		check(os.MkdirAll(filepath.Dir(retain), 0755))
		save(retain, read(image))
	}
	runner, e := os.Executable()
	check(e)
	profiles := []string{""}
	env, prefix := "FAIRY_HASH_TEST_PIPE", "fairy-hash-"
	if mode == "slow-save" {
		profiles = []string{"main", "close-write", "close-publish", "close-cleanup"}
		env, prefix = "FAIRY_HASH_SAVE_TEST_PIPE", "fairy-save-"
	}
	if mode == "source-changes" {
		env, prefix = "FAIRY_HASH_CHANGE_PIPE", "fairy-change-"
	}
	var reports []obj
	total := 0
	for _, profile := range profiles {
		pipe := `\\.\pipe\` + prefix + strings.ToLower(rand.Text())
		args := []string{"gui", "--exe", image, "--" + mode}
		if profile != "" {
			args = append(args, profile)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		cmd := exec.CommandContext(ctx, runner, args...)
		cmd.Env = append(os.Environ(), env+"="+pipe)
		var diag bytes.Buffer
		cmd.Stderr = &diag
		b, e := cmd.Output()
		cancel()
		if e != nil || diag.Len() != 0 {
			panic(fmt.Sprintf("gate: %v %s %s", e, b, diag.String()))
		}
		var r obj
		check(json.Unmarshal(b, &r))
		require(r["ok"] == true && r["verification"] == "actual-win32-hash-"+mode, "missing gate receipt")
		total += int(r["cases"].(float64))
		if mode == "source-changes" {
			old, present := os.LookupEnv(env)
			if present {
				defer os.Setenv(env, old)
			} else {
				defer os.Unsetenv(env)
			}
			check(os.Setenv(env, pipe))
			r["cli"] = changeGuard(image, root, pipe)
			r["cases"] = total + 1
			r["relaxedSharingIsTestOnly"] = true
		}
		if mode != "slow-save" {
			r["testOnlyGateBuild"] = true
			return r
		}
		reports = append(reports, r)
	}
	return obj{"ok": true, "verification": "actual-win32-hash-slow-save", "testOnlyGateBuild": true, "cases": total, "profiles": reports}
}
