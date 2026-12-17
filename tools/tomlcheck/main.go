// Command tomlcheck compares private Fairy TOML behavior to the pinned Go oracles.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type obj = map[string]any
type spec struct{ corpus, module, tests string }

var specs = map[string]spec{
	"scalars":   {"toml-scalars", "project_toml_scalars", "bounds_integer_float_calendar_and_token_consumption matches_pinned_go_scalar_kinds"},
	"contexts":  {"toml-table-contexts", "project_toml_compatibility", "matches_pinned_go_table_context_acceptance"},
	"documents": {"toml-documents", "project_toml_document", ""},
	"manifest":  {"manifest-documents", "project_manifest", "keeps_owned_manifest_values_and_missing_workspace matches_go_manifest_documents"},
}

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
func read(p string) []byte { b, e := os.ReadFile(p); check(e); return b }
func load(p string) obj    { var v obj; check(json.Unmarshal(read(p), &v)); return v }
func save(p string, v any) {
	b, e := json.MarshalIndent(v, "", "  ")
	check(e)
	check(os.WriteFile(p, append(b, '\n'), 0644))
}
func hash(p string) string { return fmt.Sprintf("%x", sha256.Sum256(read(p))) }
func abs(p string) string {
	require(p != "", "required path")
	v, e := filepath.Abs(p)
	check(e)
	return v
}
func invoke(seconds int, silent bool, args ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	var diag bytes.Buffer
	cmd.Stderr = &diag
	b, e := cmd.Output()
	require(e == nil && diag.Len() == 0 && (!silent || len(b) == 0), fmt.Sprintf("%s %v %s %s", args[0], e, b, diag.String()))
}
func authored() []any {
	text := read("examples/lexer_candidate/tests/project_toml_document.fy")
	literal := `b("(?:[^"\\]|\\.)*")`
	var list []any
	for i, pattern := range []string{`\bmanifest\(` + literal + `\)`, `let ref u8\[\] source=` + literal + ";", `document::parse\(` + literal + `\)`, `\brejected\(` + literal + `,([124])\)`} {
		for n, m := range regexp.MustCompile(pattern).FindAllSubmatch(text, -1) {
			s, e := strconv.Unquote(string(m[1]))
			check(e)
			row := obj{"name": fmt.Sprintf("%s-%d", []string{"manifest", "document", "empty", "rejected"}[i], n), "source": base64.StdEncoding.EncodeToString([]byte(s)), "candidateAccepted": i != 3}
			if i == 3 {
				row["errorCode"] = float64(m[2][0] - '0')
			}
			list = append(list, row)
		}
	}
	return list
}

type run struct {
	kind, reference, out, receipt string
	tools                         map[string]string
}

func (r run) file(n string) string { return filepath.Join(r.out, n) }
func (r run) referenceData() (obj, []any) {
	s, ok := specs[r.kind]
	require(ok, "expected --kind scalars, contexts, manifest or documents")
	p := "spec/fixtures/project-manifest/candidate-" + s.corpus + "-v1.json"
	corpus := load(p)
	require(corpus["schema"] == "fairyc.candidate-"+s.corpus+"-corpus/v1", "schema")
	cases := corpus["cases"].([]any)
	require(len(cases) > 0 && len(cases) <= 2048, "cases")
	if r.kind == "documents" {
		require(reflect.DeepEqual(cases, authored()), "authored assertions differ")
	}
	request := "request.json"
	if r.kind == "documents" || r.kind == "manifest" {
		request = "reference-request.json"
	}
	tag, tool := "fairyc.candidate-toml-documents", "document"
	if r.kind == "scalars" {
		tag, tool = "fairyc.candidate-toml-scalars", "scalar"
	}
	paths := []string{p, "tools/candidate/fairyc-candidate-toml-" + tool + "-reference/main.go", "tools/tomlcheck/main.go", "go.mod", "go.sum"}
	if r.kind == "manifest" {
		paths = append(paths, "internal/projectmanifest/manifest.go")
	}
	seen := map[any]bool{}
	for _, v := range cases {
		row := v.(obj)
		require(!seen[row["name"]], "duplicate case")
		seen[row["name"]] = true
		if r.kind != "scalars" {
			data, e := base64.StdEncoding.Strict().DecodeString(row["source"].(string))
			check(e)
			if path, ok := row["sourcePath"].(string); ok {
				require(filepath.IsLocal(path) && bytes.Equal(data, read(path)), "canonical source mismatch "+path)
				paths = append(paths, path)
			}
		}
	}
	var inputs []any
	for _, p := range paths {
		inputs = append(inputs, obj{"path": p, "sha256": hash(p)})
	}
	save(r.file(request), obj{"schema": tag + "-request/v1", "cases": cases})
	binaryPath, reportPath := r.file("reference.bin"), r.file("reference.json")
	args := []string{r.reference, r.file(request)}
	if r.kind == "scalars" {
		args = append(args, binaryPath)
	}
	args = append(args, reportPath)
	if r.kind == "manifest" {
		args = append(args, binaryPath)
	}
	before := hash(r.reference)
	invoke(30, true, args...)
	report := load(reportPath)
	rows := report["cases"].([]any)
	require(report["schema"] == tag+"-reference/v1" && len(rows) == len(cases) && hash(r.reference) == before, "reference mismatch")
	output := obj{"schema": "fairyc.candidate-toml-" + r.kind + "/v1", "passed": true, "reference": obj{"path": r.reference, "sha256": before, "reportSHA256": hash(reportPath)}, "cases": len(cases), "fullTOMLParity": false, "publicApiChanged": false, "dbChanged": false, "ciChanged": false, "pushed": false, "manifestParsingComplete": false, "projectDiscoveryComplete": false}
	wire := []byte("FYTBL001\n")
	accepted := 0
	kinds := map[string]int{"0": 0, "6": 0, "7": 0, "8": 0}
	for i, v := range rows {
		row, c := v.(obj), cases[i].(obj)
		require(c["name"] == row["name"], "case order")
		switch r.kind {
		case "scalars":
			k := fmt.Sprint(row["kind"])
			_, ok := kinds[k]
			require(ok, "kind")
			kinds[k]++
		case "manifest":
			if row["manifestAccepted"].(bool) {
				accepted++
			}
		case "documents":
			require(c["candidateAccepted"] == row["accepted"] && (!strings.HasPrefix(c["name"].(string), "manifest-") || row["manifestAccepted"] == true), "acceptance mismatch")
		case "contexts":
			b, e := base64.StdEncoding.Strict().DecodeString(c["source"].(string))
			check(e)
			require(len(b) <= 65535, "table source")
			wire = binary.LittleEndian.AppendUint16(wire, uint16(len(b)))
			value := byte(0)
			if row["accepted"].(bool) {
				accepted++
				value = 1
			}
			wire = append(wire, value)
			wire = append(wire, b...)
		}
	}
	switch r.kind {
	case "contexts":
		require(len(wire) <= 65536, "context fixture")
		check(os.WriteFile(binaryPath, wire, 0644))
		output["accepted"] = accepted
		output["acceptanceOnly"] = true
	case "documents":
		output["schema"] = "fairyc.candidate-toml-document/v1"
		output["scope"] = "Manifest value-kind syntax and document graph; no complete TOML or manifest parser parity claim"
		output["goMatches"] = len(cases)
		output["differences"] = []any{}
	case "manifest":
		output["schema"] = "fairyc.candidate-manifest/v1"
		output["scope"] = "Private closed/required field and decoded value validation on the admitted TOML syntax corpus"
		output["binaryFixtureSHA256"] = hash(binaryPath)
		output["binaryFixtureBytes"] = len(read(binaryPath))
		output["accepted"] = accepted
	case "scalars":
		output["scope"] = "Integer/float/date-time syntax and range classification for manifest error parity; values stay typed raw atoms"
		output["kinds"] = kinds
		output["fixtureSHA256"] = hash(binaryPath)
		output["fixtureBytes"] = len(read(binaryPath))
	}
	return output, inputs
}
func fresh(row obj) { p := row["path"].(string); require(hash(p) == row["sha256"], "changed input "+p) }
func (r run) verify() {
	o, inputs := r.referenceData()
	s := specs[r.kind]
	tests := strings.Fields(s.tests)
	n := len(tests)
	path := r.receipt
	docs := r.kind == "documents"
	if docs {
		n = 3
		require(path != "", "expected --native-receipt")
	} else {
		for _, name := range []string{"compiler", "builder", "candidate"} {
			require(r.tools[name] != "", "missing --"+name)
		}
		o["executionReused"] = path != ""
		if path == "" {
			path = r.file("execution/receipt.json")
			args := []string{"go", "run", "./tools/privatecheck", "--module", s.module, "--fixture", r.file("reference.bin"), "--output", filepath.Dir(path)}
			for k, p := range r.tools {
				args = append(args, "--"+k, p)
			}
			for _, test := range tests {
				args = append(args, "--test", test)
			}
			invoke(600, false, args...)
		}
	}
	execution := load(path)
	native := execution["native"].(obj)
	require(execution["passed"] == true && execution["module"] == s.module && execution["nativeTests"] == float64(n) && native["passed"] == float64(n) && native["failed"] == float64(0), "native tests")
	if !docs {
		var names []string
		for _, v := range native["tests"].([]any) {
			names = append(names, v.(obj)["identity"].(string))
		}
		for _, name := range tests {
			require(slices.Contains(names, "tests::"+s.module+"::"+name), "missing "+name)
		}
	}
	refs := execution["sourceInputs"].([]any)
	fixtures := 0
	for _, v := range append(refs, inputs...) {
		a := v.(obj)
		fresh(a)
		if !docs && strings.HasSuffix(a["path"].(string), "/reference.bin") {
			fixtures++
			require(a["sha256"] == hash(r.file("reference.bin")), "fixture mismatch")
		}
	}
	require(docs || fixtures == 1, "missing fixture")
	require(hash("examples/lexer_candidate/fairy.lock") == execution["lockSHA256"], "lock mismatch")
	tools := execution["tools"].(obj)
	for _, v := range tools {
		fresh(v.(obj))
	}
	for k, p := range r.tools {
		require(hash(p) == tools[k].(obj)["sha256"], "changed "+k)
	}
	profiles := execution["candidateExecutions"].([]any)
	require(len(profiles) == 2, "profile count")
	expected := map[any]bool{"development": true, "release": true}
	for _, v := range profiles {
		a := v.(obj)
		require(a["exit"] == float64(0) && expected[a["profile"]], "candidate profile")
		delete(expected, a["profile"])
		fresh(a)
	}
	fresh(o["reference"].(obj))
	o["sourceInputs"] = append(refs, inputs...)
	for _, k := range []string{"nativeTests", "native", "candidateExecutions", "tools", "lockSHA256", "candidatePacketSHA256"} {
		o[k] = execution[k]
	}
	o["nativeInvocations"] = execution["invocations"]
	if docs {
		o["nativeReceiptSHA256"] = hash(path)
	} else {
		o["executionReceiptSHA256"] = hash(path)
	}
	if r.kind == "scalars" {
		o["execution"] = execution
	}
	save(r.file("receipt.json"), o)
	fmt.Println(r.kind, o["cases"], "passed")
}
func main() {
	r := run{tools: map[string]string{}}
	flag.StringVar(&r.kind, "kind", "", "scalars, contexts, manifest or documents")
	flag.StringVar(&r.receipt, "reuse-execution", "", "verified prior execution")
	flag.StringVar(&r.receipt, "native-receipt", "", "native documents receipt")
	flag.StringVar(&r.reference, "reference", "", "Go reference executable")
	flag.StringVar(&r.out, "output", "", "output directory")
	for _, k := range []string{"compiler", "builder", "candidate"} {
		flag.Func(k, "tool path", func(p string) error { r.tools[k] = abs(p); return nil })
	}
	flag.Parse()
	require(flag.NArg() == 0, "unexpected argument")
	r.out = abs(r.out)
	r.reference = abs(r.reference)
	check(os.MkdirAll(r.out, 0755))
	r.verify()
}
