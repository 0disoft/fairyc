package main

import (
	"strings"
	"testing"
)

func TestInputBounds(t *testing.T) {
	for _, raw := range []string{`{"command":"resize","width":true,"height":480}`, `{"command":"resize","width":800.0,"height":480}`, `{"command":"resize","width":4097,"height":480}`, `{"command":"key","key":"alt-f4"}`, `{"command":"ime-strokes","keys":["A"]}`, `{"command":"input","text":"` + strings.Repeat("😀", 64) + `"}`, `{"command":"close"}{}`} {
		if _, _, e := parse([]byte(raw)); e == nil {
			t.Fatal(raw)
		}
	}
	for raw, want := range map[string]string{`{"command":"input","text":"한글"}`: "input\t한글", `{"command":"resize","width":4096,"height":1}`: "resize\t4096\t1", `{"command":"dpi-test","dpi":384,"width":800,"height":480}`: "dpi-test\t384\t800\t480", `{"command":"ime-strokes","keys":["a","hangul"]}`: "ime-strokes"} {
		if _, s, e := parse([]byte(raw)); e != nil || s != want {
			t.Fatal(raw, s, e)
		}
	}
}
