package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func command(dir string, seconds int, exe string, args ...string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	b, e := cmd.CombinedOutput()
	if e != nil {
		panic(fmt.Errorf("%s: %w %s", exe, e, b))
	}
	return b
}
func probe(mode string) obj {
	root := temp()
	defer os.RemoveAll(root)
	where := filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft Visual Studio/Installer/vswhere.exe")
	install := strings.TrimSpace(string(command(root, 60, where, "-latest", "-products", "*", "-property", "installationPath", "-utf8")))
	setup := filepath.Join(install, "VC/Auxiliary/Build/vcvars64.bat")
	source := abs("testing/" + mode + "_probe.c")
	options, lib := "", "user32.lib"
	var args []string
	if mode == "drop" {
		options = "/utf-8 "
		lib = "shell32.lib"
	} else {
		path := filepath.Join(root, "입력.bin")
		args = []string{path}
		b := []byte("old")
		if mode == "reader" {
			b = sequence(1234567)
		}
		save(path, b)
	}
	script := fmt.Sprintf("@echo off\r\ncall \"%s\" >nul\r\nif errorlevel 1 exit /b 1\r\ncl /nologo %s/std:c11 /W4 /WX /O2 /MT \"%s\" /Fe:probe.exe /Fo:probe.obj %s\r\n", strings.ReplaceAll(setup, "%", "%%"), options, strings.ReplaceAll(source, "%", "%%"), lib)
	save(filepath.Join(root, "build.cmd"), []byte(script))
	command(root, 60, "cmd", "/d", "/c", "build.cmd")
	b, _ := execute(filepath.Join(root, "probe.exe"), 15*time.Second, 0, args...)
	var r obj
	check(json.Unmarshal(b, &r))
	return r
}
func copyExample(root, source string, dirs, files []string) {
	for _, d := range dirs {
		check(os.CopyFS(filepath.Join(root, d), os.DirFS(filepath.Join(source, d))))
	}
	for _, n := range files {
		save(filepath.Join(root, n), read(filepath.Join(source, n)))
	}
}
func profile(compiler, source string, mib int) obj {
	require(compiler != "" && mib >= 16 && mib <= 256, "expected --compiler and --mib 16..256")
	compiler = abs(compiler)
	root := temp()
	defer os.RemoveAll(root)
	copyExample(root, source, []string{"src", "native"}, []string{"fairy.toml", "fairy.windows.json"})
	save(filepath.Join(root, "src/main.fy"), read("profiling/main.fy"))
	save(filepath.Join(root, "native/profile_clock.c"), read("profiling/clock.c"))
	path := filepath.Join(root, "fairy.windows.json")
	var config obj
	check(json.Unmarshal(read(path), &config))
	config["sources"] = append(config["sources"].([]any), "native/profile_clock.c")
	data, e := json.Marshal(config)
	check(e)
	save(path, data)
	command(root, 300, compiler, "check")
	command(root, 300, compiler, "build", "--locked", "--release")
	fixture := filepath.Join(root, "profile.bin")
	hash := fixtureFile(fixture, mib)
	var rows []obj
	for _, mode := range []string{"read", "memory", "cli", "gui"} {
		b, elapsed := execute(filepath.Join(root, "build/win32-hash.exe"), 300*time.Second, 0, mode, fixture)
		var r obj
		check(json.Unmarshal(b, &r))
		want := hash
		if mode == "read" {
			want = ""
		}
		require(r["ok"] == true && r["bytes"] == float64(mib<<20) && r["sha256"] == want, "component mismatch "+mode)
		freq := r["frequency"].(float64)
		require(freq > 0, "invalid frequency")
		measured := 0.0
		for _, field := range []string{"total", "read", "hash", "poll", "progress", "final"} {
			ticks := r[field+"Ticks"].(float64)
			r[field+"Seconds"] = ticks / freq
			if field != "total" {
				measured += ticks
			}
		}
		total := r["totalTicks"].(float64)
		require(total > 0 && measured <= total, "overlapping measurements")
		r["otherSeconds"] = (total - measured) / freq
		r["mode"] = mode
		r["processSeconds"] = elapsed
		r["MiBPerSecond"] = float64(mib) * freq / total
		rows = append(rows, r)
	}
	return obj{"ok": true, "verification": "fairy-hash-component-costs", "measurements": rows, "compilerSHA256": digest(read(compiler)), "processExited": true, "methodology": "instrumented temporary release; cached repeating file; QPC wall intervals; read-only, reused-memory SHA, file+SHA, file+SHA+actual HWND poll/100ms progress; component totals exclude startup/dialogs/close; production primitives, separate entry point"}
}
func fixtureFile(src string, mib int) string {
	f, e := os.Create(src)
	check(e)
	h := sha256.New()
	chunk := sequence(1 << 20)
	for range mib {
		_, e = f.Write(chunk)
		if e != nil {
			f.Close()
			panic(e)
		}
		h.Write(chunk)
	}
	check(f.Close())
	return fmt.Sprintf("%x", h.Sum(nil))
}
