package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

var roots = []string{
	"github.com/0disoft/fairyc/internal/cli::TestLinuxFileProgressNative",
	"github.com/0disoft/fairyc/internal/cstdlib::TestSystemHeapOOMNative",
	"github.com/0disoft/fairyc/internal/cstdlib::TestLinuxPreparedPublication",
	"github.com/0disoft/fairyc/internal/cli::TestBytesEqualExecution",
	"github.com/0disoft/fairyc/internal/cli::TestBytesCompareExecution",
	"github.com/0disoft/fairyc/internal/cli::TestCheckedI64DecimalExecution",
	"github.com/0disoft/fairyc/internal/cruntime::TestLinuxTrapReceiptProgressNative",
	"github.com/0disoft/fairyc/internal/compiler::TestPrivateVectorNestedResourceDrops",
	"github.com/0disoft/fairyc/internal/cstdlib::TestFileBufferNative",
	"github.com/0disoft/fairyc/internal/cli::TestSDKFileBufferExecution",
}

type phaseReport struct {
	Schema      string   `json:"schema"`
	Complete    bool     `json:"complete"`
	PassedCases []string `json:"passedCases"`
	Missing     []string `json:"missing"`
	Skipped     []string `json:"skipped"`
	Errors      []string `json:"errors"`
}
type timing struct {
	seconds     float64
	key, action string
}

func phase(input io.Reader, out io.Writer) phaseReport {
	r := phaseReport{Schema: "fairyc.phase2-linux-evidence/v5", PassedCases: []string{}, Missing: []string{}, Skipped: []string{}, Errors: []string{}}
	passed, skipped := map[string]bool{}, map[string]bool{}
	tails := map[string][]string{}
	running := map[string]map[string]bool{}
	var slow []timing
	scanner := bufio.NewScanner(input)
	scanner.Buffer(nil, 16<<20)
	for scanner.Scan() {
		var e *struct {
			Package, Test, Action, Output string
			Elapsed                       any
		}
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil || e == nil {
			r.Errors = append(r.Errors, "invalid test event")
			continue
		}
		p, t, a := e.Package, e.Test, e.Action
		key := p + "::" + t
		parent, _, _ := strings.Cut(t, "/")
		selected := slices.Contains(roots, p+"::"+parent)
		end := a == "pass" || a == "skip" || a == "fail"
		if t != "" {
			if a == "run" || a == "cont" {
				if running[p] == nil {
					running[p] = map[string]bool{}
				}
				running[p][t] = true
			}
			if a == "pause" || end {
				delete(running[p], t)
			}
		} else if end || a == "build-fail" {
			if a == "fail" && len(running[p]) > 0 {
				fmt.Fprintf(out, "%s: test still running at package failure: %s\n", p, strings.Join(slices.Sorted(maps.Keys(running[p])), ", "))
			}
			delete(running, p)
		}
		if e.Output != "" {
			if selected || t == "" {
				fmt.Fprint(out, e.Output)
			} else {
				tail := append(tails[key], e.Output)
				tails[key] = tail[max(0, len(tail)-80):]
			}
		}
		if a == "fail" || a == "build-fail" {
			r.Errors = append(r.Errors, "failed: "+key)
			fmt.Fprint(out, strings.Join(tails[key], ""))
		}
		if selected && a == "skip" {
			skipped[key] = true
		}
		if selected && a == "pass" {
			if passed[key] {
				r.Errors = append(r.Errors, "duplicate pass: "+key)
			}
			passed[key] = true
		}
		if end {
			delete(tails, key)
			if seconds, ok := e.Elapsed.(float64); ok && seconds >= 0 && t != "" {
				slow = append(slow, timing{seconds, key, a})
				slices.SortFunc(slow, func(a, b timing) int {
					return cmp.Or(cmp.Compare(b.seconds, a.seconds), strings.Compare(a.key, b.key), strings.Compare(a.action, b.action))
				})
				if len(slow) > 20 {
					slow = slow[:20]
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		r.Errors = append(r.Errors, err.Error())
	}
	if len(slow) > 0 {
		fmt.Fprintln(out, "Slowest Go tests (up to 20, including subtests):")
		for _, s := range slow {
			fmt.Fprintf(out, "  %vs %s %s\n", s.seconds, s.action, s.key)
		}
	}
	for _, root := range roots {
		if !passed[root] {
			r.Missing = append(r.Missing, root)
		}
		for _, suffix := range []string{"/gcc/low", "/gcc/optimized", "/clang/low", "/clang/optimized"} {
			key := root + suffix
			if passed[key] {
				r.PassedCases = append(r.PassedCases, key)
			} else {
				r.Missing = append(r.Missing, key)
			}
		}
	}
	slices.Sort(r.Missing)
	slices.Sort(r.PassedCases)
	for key := range skipped {
		r.Skipped = append(r.Skipped, key)
	}
	slices.Sort(r.Skipped)
	r.Complete = len(r.Errors)+len(r.Missing)+len(r.Skipped) == 0
	if err := json.NewEncoder(out).Encode(r); err != nil {
		r.Complete = false
	}
	return r
}
