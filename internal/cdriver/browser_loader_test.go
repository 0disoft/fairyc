package cdriver

import (
	"os"
	"strings"
	"testing"
)

func TestBrowserLoaderContract(t *testing.T) {
	frozen, err := os.ReadFile("browser_loader.mjs")
	if err != nil {
		t.Fatal(err)
	}
	p := BrowserPlan{MemoryBytes: 16 << 20, MaximumMemoryBytes: 16 << 20, Exports: []string{"answer"}}
	spec := p.loaderSpec()
	body, err := spec.body()
	if err != nil || body != string(frozen) {
		t.Fatal("ordinary browser entry point drift", err)
	}
	spec.Module = "scalar"
	if _, err = spec.Render(""); err == nil {
		t.Fatal("wrong initializer accepted")
	}
	spec.Initialization = "verified-module"
	spec.StackBytes = 4 << 20
	js, err := spec.Render("export const session=1;")
	if err != nil || !strings.Contains(string(js), "pages=256, maxPages=256, stackBytes=4194304") || !strings.Contains(string(js), `new URL("./scalar.wasm"`) || strings.Contains(string(js), "openModule(") || !strings.HasSuffix(string(js), "export const session=1;") {
		t.Fatal("invalid scalar loader", err)
	}
	for _, mutate := range []func(*LoaderSpec){
		func(p *LoaderSpec) { p.Module = "../scalar" },
		func(p *LoaderSpec) { p.Initialization = "auto" },
		func(p *LoaderSpec) { p.MemoryBytes++ },
		func(p *LoaderSpec) { p.MaximumMemoryBytes-- },
		func(p *LoaderSpec) { p.StackBytes = p.MemoryBytes },
		func(p *LoaderSpec) { p.Exports = nil },
	} {
		bad := spec
		mutate(&bad)
		if _, err = bad.Render(""); err == nil {
			t.Fatal("invalid loader accepted", bad)
		}
	}
}
