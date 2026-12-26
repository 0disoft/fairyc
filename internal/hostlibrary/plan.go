package hostlibrary

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type Input struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	SHA256 string `json:"sha256"`
}
type Unit struct {
	Source     string   `json:"source"`
	Preprocess []string `json:"preprocess"`
	Compile    []string `json:"compile"`
}
type Plan struct {
	Imports []string `json:"imports,omitempty"`
	Exports []string `json:"exports,omitempty"`
	Target  string   `json:"target"`
	Profile string   `json:"profile"`
	Release bool     `json:"release"`
	Inputs  []Input  `json:"inputs"`
	Units   []Unit   `json:"units"`
	Link    []string `json:"link"`
}

func (p Plan) ConfigurationDigest() string {
	data, _ := json.Marshal(struct {
		Target, Profile string
		Release         bool
		Units           []Unit
		Link            []string
	}{p.Target, p.Profile, p.Release, p.Units, p.Link})
	return digest(data)
}

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// buildPlan owns all execution arguments. The sorted file inventory and
// declaration-ordered units have distinct ordering in the v1 lock stream.
func (p *Project) buildPlan(release bool) (Plan, map[string][]byte) {
	return p.buildPlanFor(hostTarget(), release)
}

func (p *Project) buildPlanFor(id string, release bool) (Plan, map[string][]byte) {
	plan := Plan{Imports: slices.Clone(p.imports), Exports: slices.Clone(p.symbols), Target: id, Profile: p.profile, Release: release}
	files := maps.Clone(p.files)
	add := func(name, kind string) {
		plan.Inputs = append(plan.Inputs, Input{name, kind, digest(files[name])})
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		kind := "generated"
		switch {
		case name == manifest:
			kind = "manifest"
		case slices.Contains(p.headers, name):
			kind = "header"
		case slices.Contains(p.sources, name):
			kind = "source"
		}
		add(name, kind)
	}
	if plan.Target == windowsTarget {
		files["exports.def"] = []byte("LIBRARY fairyc_exports\nEXPORTS\n  " + strings.Join(p.symbols, "\n  ") + "\n")
		add("exports.def", "exports")
		p.planMSVC(&plan)
		return plan, files
	}
	version := ""
	if p.profile == "brownie-abi5" {
		version = "BROWNIE_5"
	}
	files["exports.map"] = []byte(version + " { global: " + strings.Join(p.symbols, "; ") + "; local: *; };\n")
	add("exports.map", "exports")
	opt := "-O0"
	if release {
		opt = "-O2"
	}
	flags := []string{"-std=gnu11", "-D_GNU_SOURCE", opt, "-fPIC", "-pthread", "-ffunction-sections", "-fdata-sections"}
	link := []string{"-shared", "-pthread", "-Wl,--gc-sections,-z,defs,--version-script=exports.map"}
	if p.profile == "brownie-abi5" {
		link = append(link, "-Wl,-soname,libbrownie.so.5")
	}
	for _, symbol := range slices.Concat(p.imports, p.symbols) {
		link = append(link, "-Wl,--require-defined="+symbol)
	}
	for i, name := range append([]string{"engine.c"}, p.sources...) {
		unit, obj := fmt.Sprintf("unit%d.i", i), fmt.Sprintf("unit%d.o", i)
		plan.Units = append(plan.Units, Unit{name, append(slices.Clone(flags), "-E", name, "-o", unit), append(slices.Clone(flags), "-c", unit, "-o", obj)})
		if p.StrictABI && i > 0 {
			u := &plan.Units[i]
			u.Preprocess = append([]string{"-include", importHeader}, u.Preprocess...)
			u.Compile = append([]string{"-Werror=old-style-definition"}, u.Compile...)
		}
		link = append(link, obj)
	}
	plan.Link = append(link, "-o", "library.so")
	return plan, files
}
