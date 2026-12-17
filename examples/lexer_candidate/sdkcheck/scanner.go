package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

func validateCorpus(b []byte) object {
	var data object
	check(json.Unmarshal(b, &data))
	profiles := data["profiles"].([]any)
	require(data["passed"] == true && len(profiles) == 2 && data["framedCases"].(float64) > 0, data)
	for _, p := range profiles {
		v := p.(object)
		require(v["passed"] == true && v["batches"].(float64) > 0 && v["malformedFrames"] == float64(23), v)
	}
	return data
}
func (s *session) scannerCorpus(receipt string) {
	const base = "examples/lexer_candidate/"
	s.dir = absolute(".cache/candidate-scanner-corpus")
	check(os.MkdirAll(s.dir, 0755))
	check(os.MkdirAll(filepath.Dir(receipt), 0755))
	var c config
	check(json.Unmarshal(read(base+"sdkcheck/cases/scanner_sdk.json"), &c))
	inputs := append([]string{base + "fixtures/scanner_protocol.fy", c.SDK}, c.Dependencies...)
	lexer, e := filepath.Glob("internal/lexer/*.go")
	check(e)
	native := append([]string{"internal/cli/fairy_lexer_corpus_test.go", "internal/cli/fairy_lexer_emitted_corpus_test.go"}, lexer...)
	native = append(native, "internal/source/budget.go")
	hashes, refs := identities(inputs), identities(native)
	manifest := s.write("sources.txt", strings.Join(inputs, "\n")+"\n")
	report := object{"schema": "fairyc.candidate-scanner-corpus/v1", "passed": false, "images": identities(s.images), "inputs": hashes, "observer": identity(base + "sdkcheck/scanner.go"), "nativeObserverSources": refs, "linuxValidated": false}
	profiles := []object{}
	defer func() { report["profiles"] = profiles; report["executions"] = s.rows; save(receipt, report) }()
	var first any
	for i, image := range s.images {
		r := invoke(360, image, "--c-modules-file", manifest)
		s.rows = append(s.rows, r)
		require(r["exit"] == 0 && r["stderr"] == "" && r["stdout"] != "" && r["timedOut"] == nil, r)
		src := r["stdout"].(string)
		unit := s.write(fmt.Sprintf("scanner-%d.c", i), src)
		id := identity(unit)
		r["generatedC"] = id
		r["stdoutBytes"] = len(src)
		r["stdout"] = ""
		if i == 0 {
			first = id["sha256"]
		}
		require(id["sha256"] == first, "candidate scanner C differs")
		output := filepath.Join(s.dir, fmt.Sprintf("native-%d.json", i))
		row := invokeEnv(360, []string{"FAIRYC_CANDIDATE_SCANNER_C=" + unit, "FAIRYC_CANDIDATE_SCANNER_RECEIPT=" + output}, "go", "test", "./internal/cli", "-run", "^TestWindowsCandidateEmittedLexerCorpus$", "-count=1", "-v", "-timeout=5m")
		s.rows = append(s.rows, row)
		require(row["timedOut"] == nil && row["exit"] == 0 && row["stderr"] == "" && strings.Contains(row["stdout"].(string), "--- PASS: TestWindowsCandidateEmittedLexerCorpus "), row)
		result := validateCorpus(read(output))
		profiles = append(profiles, object{"image": identity(image), "generatedC": identity(unit), "native": result})
		fmt.Println("PASS", i, result["framedCases"], "framed cases in 2 native profiles")
	}
	require(reflect.DeepEqual(hashes, identities(inputs)) && reflect.DeepEqual(refs, identities(native)), "scanner reference changed")
	report["passed"] = true
}
