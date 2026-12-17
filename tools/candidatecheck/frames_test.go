package main

import (
	"encoding/binary"
	"os"
	"testing"
)

func TestFrames(t *testing.T) {
	req := load("../../spec/fixtures/lexer/candidate-bootstrap-v1.json")
	var expected []M
	for _, m := range rows(req["cases"]) {
		expected = append(expected, M{"name": m["name"], "stdout": "QQ=="})
	}
	oracle := decode(encode(M{"schema": "fairyc.candidate-lexer-reference/v1", "cases": expected}))
	stream, want := frames(req, oracle)
	if len(want) != len(expected) {
		t.Fatal(len(want))
	}
	for _, m := range rows(req["cases"]) {
		n := int(binary.LittleEndian.Uint16(stream[1:3]))
		if (stream[0]&1 != 0) != m["previous"] || n != len(binaryData(str(m, "source"))) {
			t.Fatal(m)
		}
		stream = stream[3:]
		if m["limits"] != nil {
			stream = stream[16:]
		}
		stream = stream[n:]
	}
	if len(stream) > 0 {
		t.Fatal("extra bytes")
	}
	rows(oracle["cases"])[0]["name"] = "wrong"
	rejects(t, func() { frames(req, oracle) })
	if p := os.Getenv("FAIRYC_LEXER_ORACLE"); p != "" {
		frames(req, load(p))
	}
}
