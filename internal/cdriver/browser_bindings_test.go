package cdriver

import (
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
)

func TestBrowserBindingDeclarations(t *testing.T) {
	for _, profile := range cbackend.BrowserProfiles() {
		p := PlanBrowserLibrary(cbackend.CABILibrary{Browser: profile, BrowserFunctions: []cbackend.BrowserFunction{
			{Symbol: "fairy_words", Parameters: []string{"i64", "u32"}, Result: "u64"},
		}}, false)
		d := string(p.declarations())
		frames := profile.Options.BrowserFrames || profile.Options.BrowserFramesV2
		if strings.Contains(d, "class Cell") != (profile.Options.BrowserCells || profile.Options.BrowserRuntime) ||
			strings.Contains(d, "type F32Bits") != profile.Options.BrowserF32Bits ||
			strings.Contains(d, "Frame | false") != frames ||
			strings.Contains(d, "fairy_words: (arg0: bigint, arg1: number) => bigint") == frames {
			t.Fatal(profile.Name, d)
		}
	}
}

func TestFrameV2Bindings(t *testing.T) {
	profile, ok := (cbackend.CABILibraryOptions{BrowserFramesV2: true}).BrowserProfile()
	if !ok {
		t.Fatal("missing frames-v2")
	}
	p := PlanBrowserLibrary(cbackend.CABILibrary{Browser: profile}, false)
	p.EnableBindings()
	files := map[string][]byte{"fairyc.wasm": {0}, "fairyc.mjs": {1}, "build.json": {2}}
	if err := p.addBindings(files); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(files["bindings.json"]), `"schema": "fairyc.browser-bindings/v2"`) {
		t.Fatal(string(files["bindings.json"]))
	}
	decl := string(files["fairyc.d.mts"])
	if decl != string(files["fairyc.d.ts"]) || strings.Contains(decl, "tick(") {
		t.Fatal(decl)
	}
	for _, token := range []string{"readonly version: 2;", "tickBatch(deltas: Int32Array, expected?: Frame): Frame | false;", "applyPositions(positions: Int32Array, expected?: Frame): Frame | false;", "maxPages: number", "copyTo(", "grow(", "shutdown()"} {
		if !strings.Contains(decl, token) {
			t.Fatal(token)
		}
	}
}
