// Command candidatecheck runs private candidate verification from the repository root.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type M = map[string]any

const project = "examples/lexer_candidate"
const sdk = "internal/sdkstdlib/sources"

var join = filepath.Join

func must(ok bool, a ...any) {
	if !ok {
		panic(fmt.Sprint(a...))
	}
}
func check(e error) {
	if e != nil {
		panic(e)
	}
}
func abs(p string) string { must(p != "", "missing path"); v, e := filepath.Abs(p); check(e); return v }
func rel(p string) string {
	s, e := filepath.Rel(abs("."), abs(p))
	check(e)
	must(filepath.IsLocal(s), "outside repository: ", p)
	return filepath.ToSlash(s)
}
func mkdir(p string) { check(os.MkdirAll(p, 0755)) }
func fresh(p string) {
	r := rel(p)
	must(strings.HasPrefix(r, ".cache/"), "expected repository cache output")
	mkdir(filepath.Dir(p))
	check(os.Mkdir(p, 0755))
}
func read(p string) []byte     { b, e := os.ReadFile(p); check(e); return b }
func write(p string, b []byte) { mkdir(filepath.Dir(p)); check(os.WriteFile(p, b, 0644)) }
func put(p, s string)          { write(p, []byte(s)) }
func encode(x any) []byte      { b, e := json.MarshalIndent(x, "", "  "); check(e); return append(b, 10) }
func save(p string, x any)     { write(p, encode(x)) }
func decode(b []byte) (x M)    { check(json.Unmarshal(b, &x)); return }
func load(p string) M          { return decode(read(p)) }
func rows(x any) (r []M) {
	for _, u := range x.([]any) {
		r = append(r, u.(M))
	}
	return
}
func str(m M, k string) string { return m[k].(string) }
func path(m M) string          { return str(m, "path") }
func sum(b []byte) string      { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func sha(p string) string      { return sum(read(p)) }
func id(p string) M            { return M{"path": p, "sha256": sha(p)} }
func artifact(p string) M      { b := read(p); return M{"path": abs(p), "bytes": len(b), "sha256": sum(b)} }
func verify(m M) string        { p := path(m); must(sha(p) == m["sha256"], "source changed: ", p); return p }
func same(x, y any) bool       { return bytes.Equal(encode(x), encode(y)) }

type result struct {
	out, diag []byte
	code      int
	elapsed   float64
	err       error
}

func execute(cwd string, timeout int, input []byte, args ...string) result {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = cwd
	cmd.Stdin = bytes.NewReader(input)
	var b, d bytes.Buffer
	cmd.Stdout = &b
	cmd.Stderr = &d
	start := time.Now()
	e := cmd.Run()
	elapsed := time.Since(start).Seconds()
	if ctx.Err() != nil {
		e = ctx.Err()
	}
	return result{b.Bytes(), d.Bytes(), cmd.ProcessState.ExitCode(), elapsed, e}
}
func isExit(e error) bool { var x *exec.ExitError; return errors.As(e, &x) }
func (r result) want(code int) []byte {
	must(r.code == code && (r.err == nil || isExit(r.err)), r.err, " exit ", r.code, " expected ", code, " ", string(r.diag))
	return r.out
}
func (r result) clean() []byte                     { r.want(0); must(len(r.diag) == 0, string(r.diag)); return r.out }
func run(dir string, t int, args ...string) []byte { return execute(dir, t, nil, args...).clean() }

type options struct {
	refs                                                                                                    map[string]string
	phase, lane                                                                                             string
	cliOnly                                                                                                 bool
	sdkSource, probe, testReport, base, parser, runner, legacy                                              string
	appendPrior                                                                                             bool
	imagesList, exact, inputs, probeArgs                                                                    []string
	referenceReceipt                                                                                        string
	listTimeout                                                                                             float64
	kind, dev, release, workspaceBuilder, reuseBuild                                                        string
	releaseProfile, reuseNative                                                                             bool
	manifest, packet, digest, within, bootstrap, editor, input                                              string
	functions                                                                                               []string
	requireProfile                                                                                          bool
	source, tokenMode                                                                                       string
	reports                                                                                                 []string
	sourceFile                                                                                              string
	baseline, operation, vcvars                                                                             string
	checkOnly, gaps                                                                                         bool
	suite                                                                                                   string
	families                                                                                                []string
	image, compiler, label, language                                                                        string
	cases                                                                                                   []string
	goReceipt                                                                                               string
	mode, out, candidate, builder, reference, seed, driver, reuse, prior, fixtures, stage1, stage2, receipt string
	compilerOnly, commandsOnly, emitterOnly                                                                 bool
	timeout, compile, stack                                                                                 int
	profiles                                                                                                []string
}

func (o options) file(name string) string { return join(o.out, name) }

var actions = map[string]func(options){}

func main() {
	defer func() {
		if e := recover(); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
	}()
	must(len(os.Args) >= 2, "expected a candidate check command")
	o := options{mode: os.Args[1]}
	o.refs = map[string]string{}
	for _, k := range []string{"declarations", "names", "types", "modules", "hir", "mir"} {
		flag.Func(k+"-reference", "Go oracle file", func(s string) error { o.refs[k] = abs(s); return nil })
	}
	flag.StringVar(&o.phase, "phase", "", "verification phase")
	flag.StringVar(&o.lane, "lane", "", "verification lane")
	flag.BoolVar(&o.cliOnly, "cli-only", false, "only verify CLI output")
	for k, v := range map[string]*string{"output": &o.out, "candidate": &o.candidate, "builder": &o.builder, "reference": &o.reference, "seed": &o.seed, "authored-driver-receipt": &o.driver, "reuse-frontend": &o.reuse, "reuse-receipt": &o.prior, "fixtures": &o.fixtures, "stage1": &o.stage1, "stage2": &o.stage2, "build-receipt": &o.receipt} {
		flag.StringVar(v, k, "", k+" path")
	}
	defaultTimeout := 60
	if o.mode == "std-fs" || o.mode == "observe-frontend" {
		defaultTimeout = 180
	}
	if o.mode == "joined-storage" {
		defaultTimeout = 300
	}
	if o.mode == "native-fixed-point" {
		defaultTimeout = 900
	}
	flag.IntVar(&o.timeout, "frontend-timeout", defaultTimeout, "frontend seconds")
	flag.IntVar(&o.timeout, "timeout", defaultTimeout, "process timeout")
	if o.mode == "native-cli" {
		defaultTimeout = 900
	} else if o.mode == "native-tests-cli" {
		defaultTimeout = 120
	}
	flag.IntVar(&o.timeout, "invocation-timeout-seconds", defaultTimeout, "invocation seconds")
	flag.Float64Var(&o.listTimeout, "timeout-seconds", 90, "test list timeout")
	flag.StringVar(&o.referenceReceipt, "reference-receipt", "", "previous oracle report")
	flag.StringVar(&o.suite, "suite", "", "comparison suite")
	flag.StringVar(&o.receipt, "candidate-build-receipt", "", "candidate receipt")
	flag.Func("family", "fixture family", func(s string) error { o.families = append(o.families, s); return nil })
	flag.IntVar(&o.compile, "compile-timeout", 900, "builder seconds")
	flag.StringVar(&o.baseline, "baseline", "", "baseline image")
	flag.StringVar(&o.operation, "operation", "rename-file", "file operation")
	flag.StringVar(&o.vcvars, "vcvars", "", "MSVC environment script")
	for k, v := range map[string]*string{"manifest": &o.manifest, "packet": &o.packet, "packet-sha256": &o.digest, "within": &o.within, "bootstrap": &o.bootstrap, "native-stack-editor": &o.editor, "input": &o.input} {
		flag.StringVar(v, k, "", k)
	}
	flag.BoolVar(&o.requireProfile, "require-profile", false, "require phase markers")
	flag.Func("function", "LABEL=SYMBOL", func(s string) error { o.functions = append(o.functions, s); return nil })
	flag.StringVar(&o.source, "source", "", "source path")
	flag.StringVar(&o.tokenMode, "mode", "file-tokens", "file-tokens or scanner-budgets")
	flag.StringVar(&o.sourceFile, "source-file", "", "external emitted C")
	flag.Func("report", "native JSON report", func(s string) error { o.reports = append(o.reports, s); return nil })
	flag.BoolVar(&o.checkOnly, "check-only", false, "frontend only")
	flag.BoolVar(&o.gaps, "observe-gaps", false, "collect all gaps")
	flag.StringVar(&o.driver, "driver-receipt", "", "driver receipt")
	flag.StringVar(&o.kind, "kind", "values", "values or strings")
	flag.BoolVar(&o.reuseNative, "reuse-native", false, "reuse native report")
	if o.mode == "native-cli" {
		flag.StringVar(&o.release, "release", "", "release image")
	} else {
		flag.BoolVar(&o.releaseProfile, "release", false, "release profile")
	}
	flag.StringVar(&o.dev, "development", "", "development image")
	flag.StringVar(&o.workspaceBuilder, "workspace-builder", "", "workspace builder")
	flag.StringVar(&o.reuseBuild, "reuse-build", "", "prior build")
	for k, v := range map[string]*string{"sdk-source": &o.sdkSource, "probe": &o.probe, "native-test-report": &o.testReport, "base": &o.base, "parser": &o.parser, "native-runner": &o.runner, "legacy": &o.legacy} {
		flag.StringVar(v, k, "", k)
	}
	flag.BoolVar(&o.appendPrior, "append", false, "append authenticated observations")
	for k, v := range map[string]*[]string{"exact": &o.exact, "probe-arg": &o.probeArgs, "images": &o.imagesList, "extra-input": &o.inputs} {
		flag.Func(k, k+" (repeatable)", func(s string) error { *v = append(*v, s); return nil })
	}
	flag.StringVar(&o.receipt, "receipt", "", "verification receipt")
	flag.IntVar(&o.timeout, "execution-timeout", defaultTimeout, "probe execution seconds")
	flag.StringVar(&o.image, "image", "", "image to test")
	flag.StringVar(&o.compiler, "compiler", "", "lock compiler")
	flag.StringVar(&o.label, "label", "", "report label")
	flag.StringVar(&o.language, "language", "20", "fixture language revision")
	flag.Func("case", "selected case", func(s string) error { o.cases = append(o.cases, s); return nil })
	flag.StringVar(&o.goReceipt, "go-reference-build-receipt", "", "private Go reference build")
	flag.IntVar(&o.stack, "stack-reserve-bytes", -1, "compiler stack reservation")
	flag.BoolVar(&o.compilerOnly, "compiler-only", false, "emitter only")
	flag.BoolVar(&o.commandsOnly, "commands-only", false, "check/build/run")
	flag.BoolVar(&o.emitterOnly, "seed-emitter-only", false, "seed has no lexer stdin")
	flag.Func("profile", "development or release", func(p string) error {
		if p == "both" && (o.mode == "native-cli" || o.mode == "sdk") {
			return nil
		}
		must(p == "development" || p == "release", "invalid profile")
		o.profiles = append(o.profiles, p)
		return nil
	})
	check(flag.CommandLine.Parse(os.Args[2:]))
	must(flag.NArg() == 0, "unexpected positional arguments")
	must(!o.compilerOnly || !o.commandsOnly, "conflicting entries")
	must(o.stack == -1 || o.stack >= 0 && o.stack <= 16<<20 && o.stack%65536 == 0, "invalid stack reservation")
	_, e := os.Stat(project + "/fairy.toml")
	check(e)
	if o.out == "" && o.receipt != "" {
		o.out = ".cache/candidate-tagged/" + o.mode
	}
	o.out = abs(o.out)
	f, ok := actions[o.mode]
	must(ok, "unknown candidate check ", o.mode)
	f(o)
}

var modulePattern = regexp.MustCompile(`^module\s+([\w:]+);`)
var imports = regexp.MustCompile(`(?m)^import\s+([\w:]+)`)

func closure(entry, version string, bases ...string) []string {
	return rootedClosure("main", entry, version, bases...)
}
func rootedClosure(root, entry, version string, bases ...string) []string {
	modules := map[string]string{}
	for _, base := range bases {
		check(filepath.WalkDir(base, func(p string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if !d.IsDir() && strings.HasSuffix(p, ".fy") {
				m := modulePattern.FindSubmatch(read(p))
				must(m != nil && modules[string(m[1])] == "", "invalid or duplicate module ", p)
				modules[string(m[1])] = p
			}
			return nil
		}))
	}
	if entry != "" {
		modules["main"] = entry
	}
	if version != "" {
		modules["public_cli_data"] = version
	}
	seen := map[string]bool{}
	names := []string{}
	var visit func(string)
	visit = func(n string) {
		if seen[n] {
			return
		}
		seen[n] = true
		must(modules[n] != "", "missing module ", n)
		names = append(names, n)
		for _, m := range imports.FindAllSubmatch(read(modules[n]), -1) {
			visit(string(m[1]))
		}
	}
	visit(root)
	slices.Sort(names[1:])
	for i, n := range names {
		names[i] = rel(modules[n])
	}
	return names
}
