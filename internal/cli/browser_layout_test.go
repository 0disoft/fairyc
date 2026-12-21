package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/target"
)

func TestV36BrowserRecords(t *testing.T) {
	root, err := filepath.Abs("../../spec/fixtures/layout/wasm32")
	if err != nil {
		t.Fatal(err)
	}
	id := string(target.Wasm32Emscripten)
	if !target.Operations(target.Wasm32Emscripten, target.Host{}).RecordLayout {
		t.Fatal("missing browser record capability")
	}
	for _, tc := range []struct {
		name, target string
		size, align  uint64
		offsets      []uint64
	}{
		{"Header", id, 12, 4, []uint64{0, 4, 8}},
		{"Frame", id, 40, 8, []uint64{0, 4, 16, 24}},
		{"Sprite", id, 16, 4, []uint64{0, 4, 8, 12}},
		{"Header", string(target.X8664LinuxGNU), 24, 8, []uint64{0, 8, 16}},
		{"Frame", string(target.X8664LinuxGNU), 56, 8, []uint64{0, 8, 32, 40}},
		{"Sprite", string(target.X8664LinuxGNU), 16, 4, []uint64{0, 4, 8, 12}},
	} {
		code, out, msg := runForTest([]string{"layout", tc.name, "--target", tc.target, "--json"}, root)
		var r struct {
			layout.Result
			Target, Name, Schema string
		}
		if code != 0 || msg != "" || json.Unmarshal([]byte(out), &r) != nil || r.Target != tc.target || r.Name != tc.name || r.Schema != "fairyc.layout/v1" || r.SizeBytes != tc.size || r.AlignmentBytes != tc.align || len(r.Fields) != len(tc.offsets) {
			t.Fatal(code, out, msg)
		}
		for i, off := range tc.offsets {
			if r.Fields[i].OffsetBytes != off {
				t.Fatal(out)
			}
		}
	}
}

func TestV36BrowserLayoutRestrictions(t *testing.T) {
	root := boundaryProject(t, "v3")
	const record = "struct Item {\n    x: u32\n}\n"
	for _, tc := range []struct{ src, flags, want string }{
		{record, "", "natural @layout(C)"},
		{"@layout(C)\n" + record + "main() -> i32 { return 0 }\n", "", "record-only"},
		{"@layout(C)\n" + record, "--analyze", "natural records only"},
		{"@layout(C)\n" + record, "--soa 4", "natural records only"},
	} {
		putBoundary(t, root, tc.src)
		args := append([]string{"layout", "Item", "--target", string(target.Wasm32Emscripten)}, strings.Fields(tc.flags)...)
		if code, out, msg := runForTest(args, root); code == 0 || out != "" || !strings.Contains(msg, tc.want) {
			t.Fatal(code, out, msg)
		}
	}
}
