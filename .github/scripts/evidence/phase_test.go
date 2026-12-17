package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestPhase(t *testing.T) {
	var events []string
	for _, root := range roots {
		p, name, _ := strings.Cut(root, "::")
		for _, suffix := range []string{"", "/gcc/low", "/clang/low", "/gcc/optimized", "/clang/optimized"} {
			events = append(events, fmt.Sprintf(`{"Package":%q,"Test":%q,"Action":"pass"}`, p, name+suffix))
		}
	}
	run := func(rows ...string) (phaseReport, string) {
		var buf bytes.Buffer
		r := phase(strings.NewReader(strings.Join(rows, "\n")), &buf)
		return r, buf.String()
	}
	r, _ := run(events...)
	if !r.Complete || len(r.PassedCases) != 40 || r.Schema != "fairyc.phase2-linux-evidence/v5" {
		t.Fatal(r)
	}
	for i := range events {
		rows := append([]string{}, events[:i]...)
		rows = append(rows, events[i+1:]...)
		if r, _ := run(rows...); r.Complete || len(r.Missing) != 1 {
			t.Fatal(r)
		}
	}
	for _, s := range []string{"not-json", "[]", "null", events[0], strings.Replace(events[1], "pass", "skip", 1), `{"Action":"build-fail"}`, `{"Action":"fail"}`} {
		if r, _ := run(append(events, s)...); r.Complete {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"", "[]", `{"Action":"pass","Package":"wrong"}`} {
		if r, _ := run(s); r.Complete {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"TestBytesEqualExecution", "TestBytesCompareExecution", "TestCheckedI64DecimalExecution", "TestSDKFileBufferExecution", "TestFileBufferNative"} {
		rows := strings.Split(strings.ReplaceAll(strings.Join(events, "\n"), s+"/gcc/", s+"/"), "\n")
		if r, _ := run(rows...); r.Complete {
			t.Fatal(s)
		}
	}
	rows := append([]string{}, events...)
	for i := range 25 {
		rows = append(rows, fmt.Sprintf(`{"Package":"suite","Test":"TestCase/%d","Action":"pass","Elapsed":%d}`, i, i))
	}
	rows = append(rows, `{"Package":"suite","Test":"TestCase","Action":"pass","Elapsed":30}`, `{"Package":"peer","Test":"TestCase/24","Action":"skip","Elapsed":24}`, `{"Package":"suite","Action":"pass","Elapsed":120}`, `{"Test":"TestIncomplete","Action":"run","Elapsed":120}`)
	r, out := run(rows...)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if !r.Complete || len(lines) != 22 || lines[1] != "  30s pass suite::TestCase" || lines[2] != "  24s skip peer::TestCase/24" {
		t.Fatal(out)
	}
	for i := 24; i >= 7; i-- {
		if lines[27-i] != fmt.Sprintf("  %ds pass suite::TestCase/%d", i, i) {
			t.Fatal(out)
		}
	}
	rows = append(events, strings.Replace(events[0], `"pass"`, `"output","Output":"native proof"`, 1), `{"Package":"suite","Test":"Quiet","Output":"noise"}`, `{"Package":"suite","Test":"TestBad","Output":"bad assertion"}`, `{"Package":"suite","Test":"TestBad","Action":"fail","Elapsed":3.5}`, `{"Test":"Invalid","Action":"pass","Elapsed":"99"}`)
	for _, v := range []string{"Busy run", "Busy/child run", "Paused run", "Paused pause", "Resumed run", "Resumed pause", "Resumed cont", "Finished run", "Finished pass", " fail"} {
		name, a, _ := strings.Cut(v, " ")
		data, _ := json.Marshal(map[string]string{"Package": "suite", "Test": name, "Action": a})
		rows = append(rows, string(data))
	}
	r, out = run(rows...)
	if r.Complete || len(r.Errors) != 2 || strings.Contains(out, "noise") || strings.Contains(out, "Invalid") || strings.Contains(out, "Paused") || strings.Contains(out, "Finished") {
		t.Fatal(out)
	}
	for _, s := range []string{"native proof", "bad assertion", "3.5s fail suite::TestBad", "suite: test still running at package failure: Busy, Busy/child, Resumed"} {
		if !strings.Contains(out, s) {
			t.Fatal(out)
		}
	}
}
