// Command verifydesktop checks the actual Win32 starter and the published ZIP without GUI input.
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/0disoft/fairyc/internal/desktopapp"
	"github.com/0disoft/fairyc/tools/desktopcheck"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, s string) {
	if !ok {
		panic(s)
	}
}
func read(path string) []byte     { data, e := os.ReadFile(path); check(e); return data }
func write(path string, b []byte) { check(os.WriteFile(path, b, 0700)) }
func main() {
	defer func() {
		if e := recover(); e != nil {
			json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": false, "error": fmt.Sprint(e)})
			os.Exit(1)
		}
	}()
	compiler := flag.String("compiler", "fairyc.exe", "compiler image")
	companion := flag.String("companion", "", "optional candidate companion")
	standalone := flag.Bool("standalone", false, "exercise the standalone generator")
	embedded := flag.Bool("embedded", false, "verify isolated creation, console compatibility and branding")
	creationOnly := flag.Bool("creation-only", false, "only run portable creation checks")
	ui := flag.Bool("ui", false, "build and run the MSVC UI core probe")
	flag.Parse()
	if *ui {
		verifyUI()
		return
	}
	if *creationOnly {
		*embedded = true
	}
	require(!*embedded || (!*standalone && *companion == ""), "embedded mode requires only the compiler")
	parent, e := os.MkdirTemp("", "package-cli-한글-")
	check(e)
	defer os.RemoveAll(parent)
	binary := filepath.Join(parent, "fairyc.exe")
	write(binary, read(*compiler))
	sidecar := filepath.Join(parent, "fairyc-candidate-build.exe")
	if *companion != "" {
		write(sidecar, read(*companion))
	}
	project := filepath.Join(parent, "my-tool")
	win := os.Getenv("SystemRoot")
	minimal := filepath.Join(win, "System32") + ";" + win
	command := func(dir, exe, path string, code int, args ...string) []byte {
		ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+path)
		var diag bytes.Buffer
		cmd.Stderr = &diag
		out, err := cmd.Output()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code || code == 0 && diag.Len() > 0 || code != 0 && len(out) > 0 {
			panic(fmt.Sprintf("%v %v %s %s", args, err, out, diag.String()))
		}
		return out
	}
	if *embedded {
		verifyCreation(command, parent, binary, project)
		if *creationOnly {
			fmt.Println(`{"ok":true,"rejectedCreations":10,"consoleBytesPreserved":true}`)
			return
		}
	} else {
		if *standalone {
			out, e := exec.Command("go", "run", "./tools/win32starter", project, "--name", "my-tool", "--uid", "example.my-tool", "--title", `검증 "도구" Ω`).CombinedOutput()
			if e != nil {
				panic(string(out))
			}
		} else {
			command(parent, binary, "", 0, "new", "my-tool", "--uid", "example.my-tool", "--template", "win32")
		}
	}
	run := func(code int, args ...string) []byte { return command(project, binary, minimal, code, args...) }
	command(project, binary, os.Getenv("PATH"), 0, "check")
	command(project, binary, os.Getenv("PATH"), 0, "lock")
	command(project, binary, os.Getenv("PATH"), 0, "check", "--locked")
	command(project, binary, os.Getenv("PATH"), 0, "test", "--locked")
	file := func(name string) string { return filepath.Join(project, name) }
	marker := file("fairy.desktop.json")
	valid := read(marker)
	require(strings.TrimSpace(string(valid)) == `{"schema":"fairyc.desktop-tools/v1"}`, "marker")
	for _, name := range []string{"hash_file.fy", "sha256.fy", "comparison.fy"} {
		_, err := os.Stat(file("src/" + name))
		require(os.IsNotExist(err), "unexpected hash source")
	}
	settings := file("app.toml")
	original := read(settings)
	configured := bytes.Replace(original, []byte(`product_name = "my-tool"`), []byte(`product_name = "CLI 포장 Ω"`), 1)
	member := "my-tool.exe"
	if *embedded {
		member = "CliTool.exe"
		configured = bytes.Replace(configured, []byte(`executable_name = "my-tool.exe"`), []byte(`executable_name = "CliTool.exe"`), 1)
		require(bytes.Contains(configured, []byte(`company_name = ""`)), "invented company")
	}

	write(settings, configured)
	run(0, "prepare", "--all")
	run(0, "build", "--locked", "--release")
	raw := run(0, "package", "--locked", "--json")
	var report desktopapp.Report
	check(json.Unmarshal(raw, &report))
	require(report.Schema == "fairyc.package-report/v1" && !report.Signed && !report.Published && !bytes.Contains(raw, []byte(parent)) && filepath.IsLocal(report.Archive), "report")
	if *companion != "" {
		for _, action := range []string{"prepare", "validate"} {
			command(project, sidecar, minimal, 0, "--desktop", action)
		}
		data := command(project, sidecar, minimal, 0, "--desktop", "package", "--json")
		var a, b any
		check(json.Unmarshal(raw, &a))
		check(json.Unmarshal(data, &b))
		require(reflect.DeepEqual(a, b), "companion report")
	}
	archive := file(report.Archive)
	previous := read(archive)
	digest := fmt.Sprintf("%x", sha256.Sum256(previous))
	require(report.SHA256 == digest && int64(len(previous)) == report.ZipBytes && strings.Fields(string(read(archive + ".sha256")))[0] == digest, "archive checksum")
	exe := file("build/my-tool.exe")
	image := read(exe)
	z, e := zip.NewReader(bytes.NewReader(previous), int64(len(previous)))
	check(e)
	require(len(z.File) == 4, "archive size")
	extracted := filepath.Join(parent, "my-tool.exe")
	for _, entry := range z.File {
		f, e := entry.Open()
		check(e)
		data, e := io.ReadAll(f)
		check(e)
		check(f.Close())
		if entry.Name == member {
			require(bytes.Equal(data, image) && int64(len(data)) == report.ExeBytes, "packaged image")
			check(desktopapp.VerifyImage(project, data))
			write(extracted, data)
		}
	}
	data, e := desktopcheck.Verify(project, extracted)
	check(e)
	var cases struct {
		OK                              bool
		CLICases, AsyncCases, SaveCases int
	}
	check(json.Unmarshal(data, &cases))
	require(cases.OK && cases.CLICases == 26 && cases.AsyncCases == 9 && cases.SaveCases == 12, "starter verification")
	lock := read(file("fairy.lock"))
	unchanged := func() {
		require(bytes.Equal(previous, read(archive)) && bytes.Equal(image, read(exe)) && bytes.Equal(lock, read(file("fairy.lock"))), "failed package modified outputs")
	}
	write(marker, []byte(`{"schema":"unknown"}`))
	run(7, "package", "--locked")
	unchanged()
	write(marker, valid)
	write(settings, bytes.Replace(original, []byte(`executable_name = "my-tool.exe"`), []byte(`executable_name = "../escape.exe"`), 1))
	run(6, "package", "--locked")
	unchanged()

	write(settings, configured)
	domain := file("src/domain.fy")
	write(domain, append(read(domain), "\n// stale lock\n"...))
	run(7, "package", "--locked")
	unchanged()
	require(string(run(0, "package")) == "packaged: dist/my-tool-0.1.0-windows-x64.zip (unsigned, release, local only)\n", "plain report")
	check(os.Remove(marker))
	var legacy desktopapp.Report
	check(json.Unmarshal(run(0, "package", "--locked", "--json"), &legacy))
	require(legacy.Schema == report.Schema && legacy.Archive == report.Archive, "markerless report")
	if *embedded {
		check(json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": true, "verification": "embedded-win32-cli", "standaloneCompiler": true, "creationWithEmptyPath": true, "rejectedCreations": 10, "consoleBytesPreserved": true, "lockedCheckAndPolicyTest": true, "cliCases": cases.CLICases, "asyncCases": cases.AsyncCases, "saveCases": cases.SaveCases, "exeBytes": report.ExeBytes, "zipBytes": report.ZipBytes, "zipSha256": report.SHA256, "guiLaunched": false, "inputInjected": false, "published": false}))
		return
	}
	check(json.NewEncoder(os.Stdout).Encode(map[string]any{"ok": true, "verification": "win32-package-cli", "cliCases": cases.CLICases, "saveCases": cases.SaveCases, "asyncCases": cases.AsyncCases, "markerless": true, "candidateCompanion": *companion != "", "resourcePreparation": true, "preflightPreservesOutput": true, "lockedFailurePreservesLock": true, "jsonAndPlainReport": true, "exeBytes": report.ExeBytes, "zipBytes": report.ZipBytes, "guiLaunched": false, "inputInjected": false, "published": false}))
}
