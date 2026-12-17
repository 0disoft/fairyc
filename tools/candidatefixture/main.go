// Command candidatefixture prepares private compiler workspaces from repository root.
package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed sources.json
var sources []byte

type obj = map[string]any

var join = filepath.Join

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func must(b bool, msg string) {
	if !b {
		panic(msg)
	}
}
func abs(p string) string { must(p != "", "missing path"); s, e := filepath.Abs(p); check(e); return s }
func rel(p string) string { s, e := filepath.Rel(abs("."), p); check(e); return filepath.ToSlash(s) }
func mkdir(p string)      { check(os.MkdirAll(p, 0755)) }
func write(p, s string)   { mkdir(filepath.Dir(p)); check(os.WriteFile(p, []byte(s), 0644)) }
func save(p string, data any) {
	b, e := json.MarshalIndent(data, "", "  ")
	check(e)
	write(p, string(b)+"\n")
}
func sha(p string) string {
	b, e := os.ReadFile(p)
	check(e)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func cached(out string, fresh bool) {
	r, e := filepath.Rel(abs(".cache"), out)
	check(e)
	must(filepath.IsLocal(r) && r != ".", "expected output within repository .cache")
	for p := out; ; p = filepath.Dir(p) {
		_, e := os.Lstat(p)
		if os.IsNotExist(e) {
			continue
		}
		check(e)
		must(!fresh || p != out, "output already exists")
		real, e := filepath.EvalSymlinks(p)
		check(e)
		must(real == p, "indirect output path")
		break
	}
	mkdir(out)
}
func main() {
	must(len(os.Args) >= 2, "select lookup, mixed, artifact, rooted or catalog")
	mode := os.Args[1]
	revision := flag.String("language", "", "manifest revision 20 or 21 (artifact defaults to 21, private fixtures to 20)")
	output := flag.String("output", "", "repository cache subdirectory")
	compiler := flag.String("compiler", "", "reference compiler")
	root := flag.String("root", "", "catalog root")
	bin := flag.String("root-bin", "", "catalog path file")
	wide := flag.Bool("wide", false, "include 512-file directory")
	check(flag.CommandLine.Parse(os.Args[2:]))
	must(flag.NArg() == 0, "unexpected argument")
	_, e := os.Stat("tools/candidatefixture/sources.json")
	check(e)
	if *revision == "" {
		*revision = "20"
		if mode == "artifact" {
			*revision = "21"
		}
	}
	must(*revision == "20" || *revision == "21", "invalid language")
	var data map[string][]struct{ Path, Text string }
	check(json.Unmarshal(sources, &data))
	must(data[mode] != nil || mode == "rooted", "unknown mode")
	if mode == "rooted" || mode == "catalog" {
		must(runtime.GOOS == "windows", "requires Windows")
	}
	var out string
	if mode == "catalog" {
		out = abs(*root)
		*bin = abs(*bin)
	} else {
		out = abs(*output)
		if mode == "artifact" {
			*compiler = abs(*compiler)
		}
		cached(out, mode != "artifact")
	}
	base := out
	if mode == "artifact" {
		base = join(out, "workspace")
	}
	var paths []string
	var rows []obj
	for _, f := range data[mode] {
		p := join(base, f.Path)
		write(p, strings.ReplaceAll(f.Text, "fairyc-language/20", "fairyc-language/"+*revision))
		paths = append(paths, rel(p))
		rows = append(rows, obj{"path": rel(p), "sha256": sha(p)})
	}
	switch mode {
	case "lookup":
		write(join(out, "root.txt"), join(out, "fixture"))
		save(join(out, "unchanged.json"), paths)
		save(join(out, "fixture-receipt.json"), obj{"schema": "fairyc.candidate-project-lookup-fixture/v0", "sourceInputs": rows})
	case "mixed":
		write(join(out, "root.txt"), filepath.ToSlash(out))
		save(join(out, "inputs.json"), rows)
	case "rooted":
		rooted(out)
	case "catalog":
		catalog(out, *bin, *wide)
	case "artifact":
		artifact(out, base, *compiler)
	}
	fmt.Println("Prepared", mode, out)
}
func artifact(out, base, compiler string) {
	var observations []obj
	for _, args := range [][]string{{"check"}, {"lock"}, {"check", "--locked"}} {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		cmd := exec.CommandContext(ctx, compiler, args...)
		cmd.Dir = base
		var diag strings.Builder
		cmd.Stderr = &diag
		b, e := cmd.Output()
		cancel()
		must(e == nil && diag.Len() == 0, fmt.Sprint(e, diag.String()))
		observations = append(observations, obj{"argv": args, "exit": 0, "stdout": string(b), "stderr": ""})
	}
	path := filepath.ToSlash(base)
	payload := binary.BigEndian.AppendUint64([]byte("FYIDFIX0"), 0)
	payload = binary.BigEndian.AppendUint64(payload, uint64(len(path)))
	fixture := join(out, "fixture.bin")
	write(fixture, string(payload)+path)
	var paths []string
	var rows []obj
	for _, n := range []string{"fairy.toml", "fairy.lock", "src/helper.fy", "src/main.fy"} {
		p := join(base, n)
		paths = append(paths, rel(p))
		rows = append(rows, obj{"path": rel(p), "sha256": sha(p)})
	}
	save(join(out, "unchanged-workspace.json"), paths)
	save(join(out, "fixture-receipt.json"), obj{"schema": "fairyc.candidate-artifact-rebase-fixture/v0", "passed": true, "compiler": obj{"path": compiler, "sha256": sha(compiler)}, "workspace": rel(base), "observations": observations, "fixture": obj{"path": rel(fixture), "sha256": sha(fixture)}, "workspaceInputs": rows})
}

var junction func(path, target string)

func rooted(out string) {
	base := join(out, "rooted 파일")
	actual := join(base, "reparse/actual")
	external := join(base, "reparse/external")
	mkdir(actual)
	marker := join(external, "marker.bin")
	write(marker, "untouched\x00\xff")
	junction(join(actual, "redirect"), external)
	junction(join(base, "reparse/root-link"), external)
	optional := os.Symlink(marker, join(actual, "file-link")) == nil
	write(join(out, "root.txt"), base)
	save(join(out, "unchanged.json"), []string{rel(marker)})
	save(join(out, "fixture-receipt.json"), obj{"schema": "fairyc.candidate-rooted-file-fixture/v0", "base": rel(base), "junctionsCreated": 2, "optionalFileSymlinkCreated": optional, "markerSHA256": sha(marker)})
}
func catalog(base, bin string, wide bool) {
	mkdir(join(base, "Empty"))
	if wide {
		for i := range 512 {
			write(join(base, "Wide", fmt.Sprintf("p%d_module_unit_long_source_fixture_for_work.fy", i)), "module fixture;\n")
		}
	}
	write(join(base, "Reads/binary.fy"), "\x00\xff\r")
	write(join(base, "Reads/large.fy"), strings.Repeat("a", 65536)+"z")
	write(join(base, "Reads/empty.fy"), "")
	write(join(base, "InvalidUtf8/a.fy"), "module a;\n\xff")
	write(join(base, "LargeModules/large.fy"), "module large;\n"+strings.Repeat(" ", 65537-14))
	write(join(base, "LongModuleTrivia/net/http.fy"), "module net /*"+strings.Repeat("t", 70000)+"*/ :: http;\n")
	for i, n := range []string{"maximum.fy", "too-large.fy"} {
		p := join(base, "Reads", n)
		write(p, "")
		check(os.Truncate(p, int64(8388608+i)))
	}
	hits, e := filepath.Glob(join(base, "Collision", "*.fy"))
	check(e)
	must(len(hits) == 2, "filesystem merged dotted I and i")
	for _, n := range []string{"Reparse/linked", "IgnoredReparse/linked.txt"} {
		junction(join(base, n), join(base, "Good"))
	}
	write(bin, base)
}
