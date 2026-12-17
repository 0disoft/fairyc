package main

import (
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
)

func init() {
	for _, k := range []string{"foreign-calls", "enums", "enum-payloads"} {
		actions[k] = fileCases
	}
}
func enumReference(p string, positive [][]any) {
	fs := rows(load(p)["fixtures"])
	must(len(fs) == len(positive), "enum fixture count")
	lookup := map[string]M{}
	for _, f := range fs {
		lookup[str(f, "name")] = f
	}
	for _, x := range positive {
		f := lookup[x[0].(string)]
		_, body, ok := strings.Cut(string(unhex(str(f, "inputHex"))), "module main;")
		out := f["outcome"].(M)
		must(ok && strings.TrimSpace(body) == x[1] && f["outcomeOrigin"] == "go-mir-interpreter" && out["Kind"] == "return" && !truth(out["TrapCategory"]) && out["Value"] == x[2], x[0])
	}
}
func foreignC(unit string, process bool) string {
	entry := "int main(void){"
	if process {
		entry = "void fy_std_process_set_args_v0(int,char**);\nint main(int argc,char **argv){fy_std_process_set_args_v0(argc,argv);"
	}
	return "#define FY_CANDIDATE_NO_MAIN\n#include <stdio.h>\n#include <inttypes.h>\n" + unit + entry + "int32_t (*volatile entry)(void)=fy_candidate_entry;int32_t n=entry();fprintf(stderr,\"fairyc-candidate-result/v1:%\" PRId32 \"\\n\",n);return 0;}\n"
}
func projectSources() []M {
	var out []M
	for _, p := range glob(project + "/src/*.fy") {
		out = append(out, id(rel(p)))
	}
	return out
}
func fileCases(o options) {
	dir := filepath.Dir(abs(o.receipt))
	images := ids(o.imagesList)
	must(len(images) > 0, "missing --images")
	foreign, payload := o.mode == "foreign-calls", o.mode == "enum-payloads"
	if o.phase == "" {
		o.phase = "full"
	}
	must(o.phase == "full" || !foreign && o.phase == "hir", "unknown phase")
	full := o.phase == "full"
	must(!o.cliOnly || foreign, "--cli-only requires foreign-calls")
	data := decode(resource(strings.ReplaceAll(o.mode, "-", "_") + ".json"))
	positive, negative := "POSITIVES", "NEGATIVES"
	report := M{"images": images, "passed": false, "phase": o.phase, "schema": "fairyc.enum-candidate-verification/v1", "reference": nil}
	provider := join(dir, "provider.c")
	timeout := 120
	if foreign {
		timeout = 360
		if o.lane == "" {
			o.lane = "scalar"
		}
		prefix := ""
		if o.lane != "scalar" {
			prefix = strings.ToUpper(o.lane) + "_"
		}
		positive, negative = prefix+"CASES", prefix+"REJECTIONS"
		must(data[positive] != nil && data[negative] != nil, "foreign lane")
		put(provider, str(data, "PROVIDER"))
		lock := project + "/fairy.lock"
		report = M{"schema": "fairyc.candidate-" + o.lane + "-foreign-native/v1", "images": images, "passed": false, "nativeValidated": false, "nativeRunner": id(abs(o.runner)), "foreignProvider": M{"path": provider, "sha256": sha(provider), "inputHex": hex.EncodeToString(read(provider)), "method": "separate runtime/provider translation unit; ordinary C linking, no generated product logic replaced"}, "sources": projectSources(), "observer": id("tools/candidatecheck/filecases.go"), "lock": M{"sha256": sha(lock), "packages": load(lock)["packages"]}}
	} else if payload {
		report["schema"] = "fairyc.enum-payload-verification/v1"
		report["expected"] = data["EXPECTED"]
	}
	var runs observations
	fixtures, native, jobs := []M{}, []M{}, []M{}
	defer func() {
		report["cli"], report["native"] = runs, native
		if foreign {
			report["fixtures"] = fixtures
			report["nativeValidated"] = report["passed"] == true && !o.cliOnly
		}
		p := o.receipt
		if report["passed"] != true && !payload && !foreign {
			p = strings.TrimSuffix(p, filepath.Ext(p)) + ".failure.json"
		}
		save(p, report)
	}()
	expected := M{}
	traces := M{}
	positives := tuples(data[positive])
	for _, negativeCase := range []bool{false, true} {
		cases := positives
		if negativeCase {
			cases = tuples(data[negative])
		}
		modes := []string{"check-types", "hir", "mir", "c"}
		if !full && (!payload || negativeCase) {
			modes = modes[:2]
		}
		if foreign && negativeCase {
			modes = modes[2:]
		}
		for _, x := range cases {
			name := x[0].(string)
			p := fixturePath(dir, name)
			src := "module main;" + x[1].(string)
			put(p, src)
			fixture := M{"name": name, "inputHex": hex.EncodeToString([]byte(src)), "sha256": sha(p)}
			fixtures = append(fixtures, fixture)
			if negativeCase {
				fixture["expectedDiagnostic"] = x[2]
			} else if foreign {
				traces[name], expected[name] = x[2], x[3]
				fixture["expectedTrace"], fixture["expectedValue"] = x[2], x[3]
			} else if payload {
				expected[name] = data["EXPECTED"].(M)[name]
			} else {
				expected[name] = x[2]
			}
			outputs := map[string]string{}
			for _, image := range images {
				for _, mode := range modes {
					m := runs.call(name, timeout, nil, path(image), "--"+mode+"-file", p)
					if foreign {
						save(join(dir, "raw.json"), runs)
					}
					unchanged(p, src)
					if negativeCase {
						rejected(m)
						if truth(x[2]) {
							must(strings.Contains(str(m, "stderr"), x[2].(string)), m)
						}
						continue
					}
					succeeds(m)
					out := str(m, "stdout")
					must(out != "", m)
					if payload {
						prefix := map[string]string{"hir": "fairyc.enum-payload-hir/v1\n", "mir": "fairyc.enum-payload-mir/v1\n", "c": "/* fairyc.candidate-enum-payload-c/v1;"}[mode]
						must(strings.HasPrefix(out, prefix), m)
					} else if !foreign && mode == "hir" {
						must(strings.HasPrefix(out, "fairyc.enum-hir/v1\n"), m)
					}
					if mode == "c" && full || payload && (mode == "hir" || mode == "mir" && full) {
						must(outputs[mode] == "" || outputs[mode] == out, name, " divergent ", mode)
						outputs[mode] = out
					}
				}
			}
			if negativeCase || !full {
				continue
			}
			unit := join(dir, name+".c")
			code := outputs["c"]
			j := M{"name": name, "observe": true}
			if foreign {
				put(unit, code)
				unit = join(dir, name+".observed.c")
				put(unit, foreignC(code, false))
				j["foreignSource"] = provider
			} else {
				put(unit, observeC(code, false, nil))
			}
			j["source"] = unit
			jobs = append(jobs, j)
			if payload && name == "shorthand" {
				const needle = "=UINT32_C(0)"
				must(strings.Count(code, needle) == 1, name)
				corrupt := join(dir, "wrong-active-tag.c")
				put(corrupt, strings.Replace(code, needle, "=UINT32_C(1)", 1))
				jobs = append(jobs, M{"name": "wrong-active-tag", "source": corrupt, "observe": false})
			}
		}
	}
	report["cliExecutions"] = len(runs)
	if full && !o.cliOnly {
		if !foreign && !payload {
			enumReference(o.reference, positives)
			report["reference"] = id(abs(o.reference))
		}
		native, _ = nativeJobs(dir, o.runner, jobs, &runs, max(300, timeout))
		for _, m := range native {
			name := str(m, "name")
			if payload && name == "wrong-active-tag" {
				must(number(m, "trap") == 7 && m["stdout"] == "" && m["stderr"] == "", m)
				continue
			}
			must(number(m, "trap") == 0 && number(m, "exit") == 0 && m["value"] == expected[name], m)
			if foreign {
				must(m["stdout"] == traces[name] && m["foreignSHA256"] == sha(provider), m)
			} else {
				must(m["stdout"] == "" && strings.ReplaceAll(str(m, "stderr"), "\r\n", "\n") == fmt.Sprint("fairyc-candidate-result/v1:", expected[name], "\n"), m)
			}
		}
	}
	report["passed"] = true
	fmt.Println("PASS", o.mode, len(runs), "invocations", len(native), "native")
}
