package cdriver

import (
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
)

func TestBrowserCacheInputs(t *testing.T) {
	plan := func() BrowserPlan {
		return PlanBrowserLibrary(cbackend.CABILibrary{Browser: cbackend.BrowserProfiles()[0], ExportedSymbols: []string{"add"}}, true)
	}
	original, err := plan().browserKey("compiler", [32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*BrowserPlan){
		"source":    func(p *BrowserPlan) { p.library.Source += "x" },
		"header":    func(p *BrowserPlan) { p.library.Header += "x" },
		"runtime":   func(p *BrowserPlan) { p.runtimeSource = []byte("x") },
		"arguments": func(p *BrowserPlan) { p.Arguments[1] = "-O1" },
		"loader":    func(p *BrowserPlan) { p.loaderAPI += "x" },
		"profile":   func(p *BrowserPlan) { p.Profile += "x" },
		"memory":    func(p *BrowserPlan) { p.MemoryBytes *= 2 },
		"growth":    func(p *BrowserPlan) { p.MaximumMemoryBytes *= 2 },
		"stack":     func(p *BrowserPlan) { p.StackBytes *= 2 },
		"bindings":  func(p *BrowserPlan) { p.EnableBindings() },
		"signature": func(p *BrowserPlan) {
			p.library.BrowserFunctions = []cbackend.BrowserFunction{{Symbol: "add", Result: "i64"}}
		},
	} {
		p := plan()
		edit(&p)
		if k, e := p.browserKey("compiler", [32]byte{}); e != nil || k == original {
			t.Fatal(name, e)
		}
	}
}
