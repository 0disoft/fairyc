package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// verifyUI compiles the production UI core with the Windows SDK without opening a window.
func verifyUI() {
	dir, e := os.MkdirTemp("", "fairy-ui-core-")
	check(e)
	defer os.RemoveAll(dir)
	repo, e := os.Getwd()
	check(e)
	invoke := func(timeout time.Duration, exe string, args ...string) []byte {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = dir
		var diag bytes.Buffer
		cmd.Stderr = &diag
		out, e := cmd.Output()
		if e != nil || diag.Len() > 0 {
			panic(fmt.Sprintf("%s: %v %s %s", exe, e, diag.String(), out))
		}
		return out
	}
	vs := filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft Visual Studio/Installer/vswhere.exe")
	install := strings.TrimSpace(string(invoke(30*time.Second, vs, "-latest", "-products", "*", "-property", "installationPath")))
	require(filepath.IsAbs(install), "missing Visual Studio")
	setup := filepath.Join(install, "VC/Auxiliary/Build/vcvars64.bat")
	source := filepath.Join(repo, "modules/win32_ui")
	batch := filepath.Join(dir, "build.cmd")
	write(batch, fmt.Appendf(nil, "@echo off\r\ncall \"%s\" >nul\r\nif errorlevel 1 exit /b 1\r\ncl /nologo /std:c11 /W4 /WX /O2 /MT /I\"%s\" \"%s\" \"%s\" /Fe:probe.exe user32.lib gdi32.lib ole32.lib\r\n", setup, source, filepath.Join(repo, "tools/testing/win32_ui_probe.c"), filepath.Join(source, "native/ui_core.c")))
	invoke(time.Minute, "cmd", "/d", "/c", "build.cmd")
	data := invoke(15*time.Second, filepath.Join(dir, "probe.exe"))
	require(json.Valid(data), "invalid UI report")
	_, e = os.Stdout.Write(data)
	check(e)
}
