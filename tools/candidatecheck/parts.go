package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

type bundle struct {
	header, pool        []byte
	units               [][]byte
	frames, definitions int
}

func decodeParts(b []byte) bundle {
	const magic = "FYCPARTS1\n"
	must(bytes.HasPrefix(b, []byte(magic)), "packet magic")
	b = b[len(magic):]
	integer := regexp.MustCompile(`^(0|[1-9][0-9]{0,7})$`)
	number := func() int {
		n, tail, ok := bytes.Cut(b, []byte{10})
		must(ok && integer.Match(n), "part length")
		b = tail
		return asInt(string(n))
	}
	text := func() []byte {
		n := number()
		must(n > 0 && n <= 2097152 && n <= len(b), "part size")
		v := b[:n]
		b = b[n:]
		return v
	}
	h, p := text(), text()
	n := number()
	must(n > 0 && n <= 4096, "unit count")
	r := bundle{header: h, pool: p}
	for range n {
		r.units = append(r.units, text())
	}
	must(len(b) == 0, "trailing packet data")
	return r
}
func parseParts(b []byte, complete bool) bundle {
	r := decodeParts(b)
	h, p := r.header, r.pool
	must(bytes.HasPrefix(h, []byte("#ifndef FY_CANDIDATE_PROJECT_HEADER_V1\n")) && bytes.HasSuffix(h, []byte("#endif\n")) && !bytes.Contains(h, []byte("static const uint8_t fy_unit_literal_")), "header")
	must(bytes.HasPrefix(p, []byte("/* fairyc.candidate-project-literals-c/v1 */\n#include \"fy_project.h\"\n")), "literal pool")
	declarations := regexp.MustCompile(`extern const uint8_t fy_unit_literal_([0-9a-f]{64})\[\];`).FindAllSubmatch(h, -1)
	defs := literals(regexp.MustCompile(`(?m)^const uint8_t fy_unit_literal_([0-9a-f]{64})\[\]=\{([0-9,]+)\};$`).FindAllSubmatch(p, -1))
	must(len(declarations) == len(defs), "literal count")
	for i, s := range defs {
		must(string(declarations[i][1]) == s, "literal order")
	}
	r.definitions = len(defs)
	pattern := regexp.MustCompile(`(?m)^extern [^\n]+ fy_fn_([0-9]+)\([^\n]*\)\{`)
	last, entries := -1, 0
	for _, u := range r.units {
		must(bytes.HasPrefix(u, []byte("/* fairyc.candidate-project-unit-c/v1 */\n#include \"fy_project.h\"\n")) && !bytes.Contains(u, []byte("const uint8_t fy_unit_literal_")), "unit")
		for _, m := range pattern.FindAllSubmatch(u, -1) {
			id := asInt(string(m[1]))
			r.frames++
			must(id > last && id <= 16384 && (!complete || id == r.frames), "frame sequence")
			last = id
		}
		entries += bytes.Count(u, []byte("int32_t fy_candidate_entry(void){"))
	}
	must(entries == 1 && r.frames > 0, "incomplete bundle")
	return r
}
func init() { actions["project-c-parts"] = projectParts }
func projectParts(o options) {
	if o.suite == "" {
		o.suite = "partition"
	}
	must((o.suite == "entry" || o.suite == "partition") && len(o.reports) == 1, "expected suite and one report")
	tests, _ := loadCases(o, true)
	m := load(o.reports[0])
	must(m["profile"] == "release" && m["target"] == "x86_64-windows-msvc" && number(m, "failed") == 0, "native target")
	cases := map[string][]byte{}
	for label, test := range tests {
		parts := strings.Split(label, "::")
		n := parts[len(parts)-1]
		_, seen := cases[n]
		must(!seen, "duplicate case")
		cases[n] = captured(test)
	}
	const pointer = "project_c_partition_preserves_literal_pointer_identity"
	const entry = "project_c_entry_partition_keeps_nested_result_cleanup_and_omits_unused_bodies"
	type want struct {
		frames int
		trace  string
	}
	expected := map[string]want{pointer: {4, ""}}
	stress := ""
	if o.suite == "partition" {
		const k = "literal_pool_indexes_duplicates_and_sorts_large_unique_sets"
		stress = string(cases[k])
		delete(cases, k)
		must(regexp.MustCompile(`^work \d+ bytes \d+\nsha256 865a689f953e2a39bad216b2f9863d4f80058be03c5e03994834396ed3f0df48\n$`).MatchString(stress), "legacy stress")
		expected["project_c_partition_links_shared_nominal_cleanup_across_units"] = want{3, "7,"}
		expected["project_c_partition_keeps_generic_instance_namespaces"] = want{5, ""}
	} else {
		expected[entry] = want{4, "99,7,"}
	}
	must(len(cases) == len(expected), "case count")
	c := environment(o.vcvars)
	results := M{}
	for name, w := range expected {
		data := cases[name]
		r := parseParts(data, name != entry)
		must(r.frames == w.frames, "frame count")
		if name == pointer {
			must(r.definitions == 3, "literal definitions")
		}
		if name == entry {
			must(len(r.units) == 6 && len(regexp.MustCompile(`(?m)^static void fy_unit_drop_[0-9]+\([^\n]*\)\{`).FindAll(r.header, -1)) == 3, "drop definitions")
			for _, u := range r.units {
				must(!bytes.Contains(u, []byte("unused_cleanup(")), "unused cleanup")
			}
		}
		dir := o.file(name)
		write(join(dir, "fy_project.h"), r.header)
		sources := []string{join(dir, "fy_literals.c")}
		write(sources[0], r.pool)
		size := len(r.pool)
		for i, u := range r.units {
			p := join(dir, fmt.Sprintf("fy_unit_%d.c", i))
			write(p, u)
			sources = append(sources, p)
			size += len(u)
		}
		shim := join(dir, "trap.c")
		write(shim, append([]byte("#include <stdio.h>\nvoid observe_cleanup(int n){printf(\"%d,\",n);}\n"), resource("sdk.c.txt")...))
		sources = append(sources, shim)
		var obs []M
		for _, p := range cProfiles {
			exe, build := c.build(dir, "project", p, sources...)
			x := cRun(dir, nil, nil, exe)
			must(x["exit"] == 0 && x["stdout"] == w.trace && x["stderr"] == "", x)
			obs = append(obs, M{"profile": p, "build": build, "run": x})
		}
		results[name] = M{"frames": r.frames, "units": len(r.units), "literalDefinitions": r.definitions, "headerBytes": len(r.header), "sourceBytes": size, "packetSHA256": sum(data), "executions": obs}
	}
	save(o.file("execution.json"), M{"schema": "fairyc.candidate-project-c-parts-execution/v1", "passed": true, "compiler": c.exe, "nativeReport": o.reports[0], "literalLegacyStress": stress, "cases": results})
}
