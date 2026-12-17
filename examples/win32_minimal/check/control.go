package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

var control func(string, string) obj

func dimension(x any, lo, hi int) (int, bool) {
	var v int
	switch n := x.(type) {
	case int:
		v = n
	case json.Number:
		i, e := n.Int64()
		if e != nil {
			return 0, false
		}
		v = int(i)
	default:
		return 0, false
	}
	return v, v >= lo && v <= hi
}
func parse(b []byte) (obj, string, error) {
	invalid := func() (obj, string, error) { return nil, "", fmt.Errorf("invalid control request") }
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.UseNumber()
	var v obj
	if !utf8.Valid(b) || decoder.Decode(&v) != nil || decoder.Decode(new(any)) != io.EOF {
		return invalid()
	}
	k, _ := v["command"].(string)
	switch k {
	case "state", "close", "click", "drag-resize", "close-button", "alt-f4":
		if len(v) == 1 {
			return v, k, nil
		}
	case "input":
		text, ok := v["text"].(string)
		if ok && len(v) == 2 && !strings.ContainsAny(text, "\r\n\x00") && len(utf16.Encode([]rune(text))) <= 127 {
			return v, "input\t" + text, nil
		}
	case "resize", "dpi-test":
		w, a := dimension(v["width"], 1, 4096)
		h, d := dimension(v["height"], 1, 4096)
		if !a || !d {
			return invalid()
		}
		if k == "resize" && len(v) == 3 {
			return v, fmt.Sprintf("resize\t%d\t%d", w, h), nil
		}
		dpi, ok := dimension(v["dpi"], 96, 384)
		if k == "dpi-test" && len(v) == 4 && ok {
			return v, fmt.Sprintf("dpi-test\t%d\t%d\t%d", dpi, w, h), nil
		}
	case "key":
		name, _ := v["key"].(string)
		if !map[string]bool{"tab": true, "shift-tab": true, "ctrl-tab": true, "enter": true, "escape": true, "ctrl-enter": true}[name] {
			return invalid()
		}
		if len(v) == 2 {
			v["focus"] = "input"
			if strings.HasSuffix(name, "tab") {
				v["focus"] = "keep"
			}
		}
		if len(v) == 3 && (v["focus"] == "apply" || v["focus"] == "input" || v["focus"] == "keep") {
			return v, k, nil
		}
	case "ime-strokes":
		values, ok := v["keys"].([]any)
		if !ok || len(values) < 1 || len(values) > 32 || len(v) != 2 {
			return invalid()
		}
		var strokes []byte
		for _, item := range values {
			name, _ := item.(string)
			code := map[string]byte{"backspace": 8, "tab": 9, "enter": 13, "hangul": 21, "escape": 27, "space": 32}[name]
			if len(name) == 1 && name[0] >= 'a' && name[0] <= 'z' {
				code = name[0] - 32
			}
			if code == 0 {
				return invalid()
			}
			strokes = append(strokes, code)
		}
		v["keys"] = strokes
		return v, k, nil
	}
	return invalid()
}
func serve(initial obj, request func(obj, string) obj) {
	r := bufio.NewReaderSize(os.Stdin, 4097)
	out := json.NewEncoder(os.Stdout)
	check(out.Encode(initial))
	for {
		line, e := r.ReadSlice('\n')
		require(len(line) <= 4096, "request exceeds 4096 bytes")
		if len(line) == 0 && e == io.EOF {
			return
		}
		if e != io.EOF {
			check(e)
		}
		v, cmd, err := parse(line)
		if err != nil {
			check(out.Encode(obj{"ok": false, "error": err.Error()}))
			continue
		}
		reply := request(v, cmd)
		check(out.Encode(reply))
		if reply["closed"] == true {
			return
		}
	}
}
