// Command lockedcheck compares cached and plain checks with identical inputs.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func write(p, body string) { check(os.WriteFile(p, []byte(body), 0644)) }
func fixture(dir string, small bool) {
	n, m := 8, 64
	if small {
		n, m = 1, 4
	}
	manifest := func(name string) string {
		return fmt.Sprintf(`schema = "fairyc.manifest/v1"
[package]
uid = "bench.cache.%s"
name = "%s"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
`, name, name)
	}
	var paths, imports, values []string
	var dependencies strings.Builder
	for i := range n {
		name := fmt.Sprintf("p%d", i)
		member := filepath.Join(dir, "packages", name)
		check(os.MkdirAll(filepath.Join(member, "src"), 0755))
		write(filepath.Join(member, "fairy.toml"), manifest(name))
		var body strings.Builder
		fmt.Fprintf(&body, "module %s;\n", name)
		for j := range m {
			fmt.Fprintf(&body, "fn i32 f%d() { return %d; }\n", j, j)
		}
		body.WriteString("pub fn i32 value() { return f0(); }\n")
		write(filepath.Join(member, "src", name+".fy"), body.String())
		paths = append(paths, `"packages/`+name+`"`)
		imports = append(imports, "import "+name+" as "+name+";")
		values = append(values, name+"::value()")
		fmt.Fprintf(&dependencies, "[dependencies.%s]\npath = \"packages/%s\"\nversion = \"1.0.0\"\nfeatures = []\n", name, name)
	}
	check(os.Mkdir(filepath.Join(dir, "src"), 0755))
	write(filepath.Join(dir, "src/main.fy"), "module main;\n"+strings.Join(imports, "\n")+"\nfn i32 main() { return "+strings.Join(values, " + ")+"; }\n")
	write(filepath.Join(dir, "fairy.toml"), manifest("app")+"[workspace]\nmembers = ["+strings.Join(paths, ", ")+"]\n"+dependencies.String())
}

type result struct {
	Initial float64              `json:"initial_lock_ms"`
	Edits   []float64            `json:"edit_locks_ms"`
	Samples map[string][]float64 `json:"samples_ms"`
	Median  map[string]float64   `json:"median_ms"`
}

func main() {
	exe := flag.String("fairyc", "", "candidate path")
	base := flag.String("baseline", "", "optional baseline")
	samples := flag.Int("samples", 11, "sample count")
	asJSON := flag.Bool("json", false, "compare JSON outputs")
	small := flag.Bool("small", false, "one dependency")
	dest := flag.String("fixture", "", "only create fixture")
	flag.Parse()
	if *exe == "" || *samples <= 0 {
		panic("supply --fairyc PATH and positive sample count")
	}
	if *dest != "" {
		check(os.Mkdir(*dest, 0755))
		fixture(*dest, *small)
		return
	}
	root, e := os.MkdirTemp("", "locked-check-")
	check(e)
	defer os.RemoveAll(root)
	labels := []string{"candidate"}
	if *base != "" {
		labels = append(labels, "baseline")
	}
	resultSet := map[string]map[string]*result{}
	for _, scenario := range []string{"unchanged", "private", "public"} {
		results := map[string]*result{}
		resultSet[scenario] = results
		modes := []string{"plain", "cache"}
		provider := func(label string) string { return filepath.Join(root, scenario, label, "packages/p0/src/p0.fy") }
		invoke := func(label, mode string) (float64, string) {
			path := *exe
			if label == "baseline" {
				path = *base
			}
			path, e := filepath.Abs(path)
			check(e)
			args := []string{"lock"}
			if mode != "" {
				args = []string{"check", "--locked"}
				if mode == "cache" {
					args = append(args, "--cache")
				}
				if *asJSON {
					args = append(args, "--json")
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, path, args...)
			cmd.Dir = filepath.Join(root, scenario, label)
			var diag bytes.Buffer
			cmd.Stderr = &diag
			start := time.Now()
			out, e := cmd.Output()
			elapsed := time.Since(start).Nanoseconds()
			if e != nil || diag.Len() != 0 {
				panic(fmt.Sprintf("%v %v %s", args, e, diag.String()))
			}
			return math.RoundToEven(float64(elapsed)/1000) / 1000, string(out)
		}
		for _, label := range labels {
			fixture(filepath.Join(root, scenario, label), *small)
			initial, _ := invoke(label, "")
			for _, mode := range modes {
				invoke(label, mode)
			}
			results[label] = &result{initial, []float64{}, map[string][]float64{}, map[string]float64{}}
		}
		original, e := os.ReadFile(provider("candidate"))
		check(e)
		for i := range *samples {
			outputs := map[string]bool{}
			for j := range labels {
				if i%2 != 0 {
					j = len(labels) - 1 - j
				}
				label := labels[j]
				r := results[label]
				switch scenario {
				case "private":
					write(provider(label), strings.Replace(string(original), "return 0;", fmt.Sprintf("return %d;", 1000+i), 1))
				case "public":
					write(provider(label), string(original)+fmt.Sprintf("pub fn i32 extra%d() { return 0; }\n", i))
				}
				if scenario != "unchanged" {
					elapsed, _ := invoke(label, "")
					r.Edits = append(r.Edits, elapsed)
				}
				for k := range modes {
					mode := modes[(i+k)%2]
					elapsed, out := invoke(label, mode)
					outputs[out] = true
					r.Samples[mode] = append(r.Samples[mode], elapsed)
				}
			}
			if len(outputs) != 1 {
				panic(fmt.Sprintf("%s sample %d outputs differ", scenario, i))
			}
		}
		for _, r := range results {
			for mode, v := range r.Samples {
				a := slices.Clone(v)
				slices.Sort(a)
				r.Median[mode] = math.RoundToEven((a[(len(a)-1)/2]+a[len(a)/2])*500) / 1000
			}
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	check(enc.Encode(resultSet))
}
