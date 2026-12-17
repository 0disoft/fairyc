// Command linuxvalidation plans an explicit subset of Linux native tests.
// Execution requires --execute. Handoff packaging never runs the selected tests.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

type object = map[string]any

var groups = map[string]struct {
	pkg   string
	tests []string
}{
	"candidatebuild": {"internal/candidatebuild", []string{"TestLinuxPacketBuildAndPublication", "TestLinuxPacketProcessArguments"}},
	"runtime":        {"internal/cli", []string{"TestLinuxGNUCompanionRuntime", "TestLinuxGNUCompanionRuntimeAssets", "TestLinuxGNUCompanionNative"}},
	"trap-runtime":   {"internal/cruntime", []string{"TestLinuxTrapReceiptProgressNative"}},
	"cli":            {"internal/cli", []string{"TestLinuxFileCLI"}},
	"fetch-native":   {"internal/cli", []string{"TestLinuxRemoteObservedReadNative", "TestLinuxRemoteOfflineNative", "TestLinuxRemoteOnlineNative"}},
	"fetch-host":     {"internal/candidatehost", []string{"TestLinuxPackageDirectoryAdapterNative", "TestLinuxPackageFileAdapterNative", "TestLinuxClockAdapterNative", "TestLinuxHTTPSWorkerRejectsUntrustedNative", "TestLinuxHTTPSParentProcessNative", "TestLinuxHTTPSParentRejectsUntrustedNative", "TestLinuxHTTPSParentTLSDeadlineNative"}},
}
var overrides = map[string]string{"GOTOOLCHAIN": "local", "GOPROXY": "off", "GOSUMDB": "off", "GOWORK": "off", "GOENV": "off", "GOFLAGS": "", "GOOS": "linux", "GOARCH": "amd64", "CGO_ENABLED": "1"}
var probes = []struct{ name, command string }{
	{"git-sha", "git --no-optional-locks rev-parse HEAD"}, {"git-dirty", "git --no-optional-locks status --porcelain --untracked-files=normal"}, {"go-version", "go version"}, {"go-env", "go env -json GOVERSION GOOS GOARCH CGO_ENABLED"}, {"gcc-version", "gcc --version"}, {"clang-version", "clang --version"}, {"libcurl-version", "pkg-config --modversion libcurl"},
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}
func read(p string) []byte    { b, e := os.ReadFile(p); check(e); return b }
func encode(v any) []byte     { b, e := json.MarshalIndent(v, "", "  "); check(e); return append(b, '\n') }
func save(path string, v any) { check(os.WriteFile(path, encode(v), 0600)) }
func now() string             { return time.Now().UTC().Format(time.RFC3339Nano) }
func environment() []string {
	var env []string
	for _, pair := range os.Environ() {
		k, _, _ := strings.Cut(pair, "=")
		k = strings.ToUpper(k)
		if _, ok := overrides[k]; !ok && !strings.HasPrefix(k, "FAIRYC_") {
			env = append(env, pair)
		}
	}
	for k, v := range overrides {
		env = append(env, k+"="+v)
	}
	return env
}

type command struct {
	Group   string            `json:"group"`
	Package string            `json:"package"`
	Roots   []string          `json:"roots"`
	Sources map[string]string `json:"sources"`
	Args    []string          `json:"argv"`
	Timeout int               `json:"timeoutSeconds"`
}
type plan struct {
	Mode        string            `json:"mode"`
	Root        string            `json:"cwd"`
	Groups      []string          `json:"groups"`
	Environment map[string]string `json:"environmentOverrides"`
	Commands    []command         `json:"commands"`
	OptIns      object            `json:"requiredOptIns"`
	Note        string            `json:"note"`
}

func makePlan(source fs.FS, root string, names []string, timeout int) plan {
	require(timeout > 0 && timeout <= 3600, "expected --timeout-seconds 1..3600")
	if len(names) == 0 {
		names = []string{"candidatebuild", "trap-runtime"}
	}
	p := plan{Mode: "plan", Root: root, Environment: overrides, OptIns: object{}, Note: "Plan only. No tools invoked. Full CLI requires --group cli. Selected roots require no FAIRYC_* integration opt-ins."}
	for _, name := range names {
		if slices.Contains(p.Groups, name) {
			continue
		}
		g, ok := groups[name]
		require(ok, "unknown group "+name)
		p.Groups = append(p.Groups, name)
		owners := map[string]string{}
		list, e := fs.Glob(source, g.pkg+"/*_test.go")
		check(e)
		pattern := regexp.MustCompile(`(?m)^func (` + strings.Join(g.tests, "|") + `)\(t \*testing\.T\)`)
		for _, path := range list {
			b, e := fs.ReadFile(source, path)
			check(e)
			for _, m := range pattern.FindAllSubmatch(b, -1) {
				key := string(m[1])
				require(owners[key] == "", "ambiguous test "+key)
				owners[key] = path
			}
		}
		require(len(owners) == len(g.tests), name+": missing test root")
		args := []string{"go", "test", "-mod=readonly", "-count=1", "-json", "-timeout", fmt.Sprintf("%ds", timeout), "./" + g.pkg, "-run", "^(" + strings.Join(g.tests, "|") + ")$"}
		p.Commands = append(p.Commands, command{name, "./" + g.pkg, g.tests, owners, args, timeout + 30})
	}
	return p
}
func summarize(path string, names []string) object {
	f, e := os.Open(path)
	check(e)
	defer f.Close()
	results := map[string]object{}
	for _, name := range names {
		results[name] = object{"status": "missing", "skips": []string{}}
	}
	problems := []string{}
	failed := false
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 16<<20)
	for i := 1; sc.Scan(); i++ {
		var event object
		valid := json.Unmarshal(sc.Bytes(), &event) == nil
		action, ok := event["Action"].(string)
		valid = valid && ok
		for _, k := range []string{"Test", "Package", "Output"} {
			if v, exists := event[k]; exists {
				_, ok := v.(string)
				valid = valid && ok
			}
		}
		if !valid {
			problems = append(problems, fmt.Sprintf("invalid Go JSON at line %d", i))
			continue
		}
		if action == "fail" || action == "build-fail" {
			failed = true
		}
		test, _ := event["Test"].(string)
		name, _, _ := strings.Cut(test, "/")
		r, ok := results[name]
		if !ok {
			continue
		}
		if action == "skip" {
			r["skips"] = append(r["skips"].([]string), test)
		}
		if name == test && (action == "pass" || action == "fail" || action == "skip") {
			if r["status"] != "missing" {
				problems = append(problems, "duplicate terminal event: "+name)
			}
			r["status"] = action
		}
	}
	if sc.Err() != nil {
		problems = append(problems, sc.Err().Error())
	}
	complete := !failed && len(problems) == 0
	for _, r := range results {
		if r["status"] == "pass" && len(r["skips"].([]string)) > 0 {
			r["status"] = "partial"
		}
		complete = complete && r["status"] == "pass"
	}
	return object{"roots": results, "parseErrors": problems, "packageFailed": failed, "complete": complete}
}

type runner func(context.Context, string, string, string, []string, int) object

func invoke(parent context.Context, root, dir, name string, args []string, seconds int) object {
	r := object{"argv": args, "cwd": root, "startedAt": now(), "stdout": name + ".stdout", "stderr": name + ".stderr", "timeoutSeconds": seconds, "timedOut": false, "interrupted": false, "exitCode": nil}
	start := time.Now()
	out, e := os.Create(filepath.Join(dir, name+".stdout"))
	check(e)
	defer out.Close()
	errFile, e := os.Create(filepath.Join(dir, name+".stderr"))
	check(e)
	defer errFile.Close()
	ctx, cancel := context.WithTimeout(parent, time.Duration(seconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = root
	cmd.Env = environment()
	cmd.Stdout = out
	cmd.Stderr = errFile
	code, e := executeGroup(cmd)
	effective := code
	if e != nil {
		r["launchError"] = e.Error()
		effective = 127
	} else {
		r["exitCode"] = code
		if code < 0 {
			effective = 128 - code
		}
	}
	if ctx.Err() == context.Canceled {
		effective = 130
		r["interrupted"] = true
	} else if ctx.Err() == context.DeadlineExceeded {
		effective = 124
		r["timedOut"] = true
	}
	r["effectiveExitCode"] = effective
	r["durationSeconds"] = time.Since(start).Seconds()
	return r
}
func collect(ctx context.Context, p plan, dir string, run runner) int {
	dst := filepath.Join(dir, "receipt.json")
	receipt := object{"mode": "execute", "startedAt": now(), "host": object{"system": "Linux", "machine": "x86_64", "go": runtime.Version()}, "plan": p, "tools": []object{}, "commands": []object{}, "complete": false}
	save(dst, receipt)
	status := 0
	stopped := false
	complete := true
	record := func(r object) {
		code := r["effectiveExitCode"].(int)
		if status == 0 {
			status = code
		}
		if r["interrupted"] == true {
			stopped = true
		}
		save(dst, receipt)
	}
	for _, probe := range probes {
		if stopped || ctx.Err() != nil {
			stopped = true
			break
		}
		r := run(ctx, p.Root, dir, probe.name, strings.Fields(probe.command), 30)
		r["name"] = probe.name
		receipt["tools"] = append(receipt["tools"].([]object), r)
		record(r)
	}
	for _, c := range p.Commands {
		if stopped || ctx.Err() != nil {
			stopped = true
			var skipped object
			check(json.Unmarshal(encode(c), &skipped))
			skipped["status"] = "not-run"
			skipped["reason"] = "collector interrupted"
			receipt["commands"] = append(receipt["commands"].([]object), skipped)
			continue
		}
		r := run(ctx, p.Root, dir, c.Group, c.Args, c.Timeout)
		r["group"] = c.Group
		receipt["commands"] = append(receipt["commands"].([]object), r)
		record(r)
		summary := summarize(filepath.Join(dir, r["stdout"].(string)), c.Roots)
		r["evidence"] = summary
		if status == 0 && (summary["packageFailed"] == true || len(summary["parseErrors"].([]string)) != 0) {
			status = 1
		}
		complete = complete && summary["complete"] == true
		save(dst, receipt)
	}
	if stopped {
		status = 130
	} else if status == 0 && !complete {
		status = 3
	}
	receipt["complete"] = status == 0
	receipt["exitCode"] = status
	receipt["finishedAt"] = now()
	save(dst, receipt)
	return status
}
func app() int {
	handoff := flag.Bool("handoff", false, "package a committed snapshot with an unexecuted plan")
	execute := flag.Bool("execute", false, "execute on native Linux amd64")
	output := flag.String("output", "", "new output directory")
	timeout := flag.Int("timeout-seconds", 900, "per-group deadline")
	var selected []string
	flag.Func("group", "test group", func(v string) error { selected = append(selected, v); return nil })
	flag.Parse()
	require(*output != "" && flag.NArg() == 0, "expected --output DIR")
	require(!*execute || runtime.GOOS == "linux" && runtime.GOARCH == "amd64", "--execute requires native Linux amd64")
	root, e := os.Getwd()
	check(e)
	if *handoff {
		require(!*execute && len(selected) == 0, "handoff requires all groups and no execution")
		deadline := 3600
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "timeout-seconds" {
				deadline = *timeout
			}
		})
		fmt.Print(string(encode(pack(root, *output, deadline))))
		return 0
	}
	p := makePlan(os.DirFS(root), root, selected, *timeout)
	check(os.MkdirAll(filepath.Dir(*output), 0755))
	check(os.Mkdir(*output, 0700))
	save(filepath.Join(*output, "plan.json"), p)
	if !*execute {
		fmt.Println("Plan only:", filepath.Join(*output, "plan.json"))
		return 0
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return collect(ctx, p, *output, invoke)
}
func main() { os.Exit(app()) }
