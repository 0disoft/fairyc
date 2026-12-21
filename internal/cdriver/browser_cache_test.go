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

func TestFrameV2CacheContract(t *testing.T) {
	makePlan := func(batch, bindings bool) BrowserPlan {
		profile, ok := (cbackend.CABILibraryOptions{BrowserFrames: !batch, BrowserFramesV2: batch}).BrowserProfile()
		if !ok {
			t.Fatal("missing frames profile")
		}
		p := PlanBrowserLibrary(cbackend.CABILibrary{Browser: profile, ExportedSymbols: []string{"fairy_step"}}, true)
		if bindings {
			p.EnableBindings()
		}
		return p
	}
	key := func(p BrowserPlan) [32]byte {
		k, err := p.browserKey("compiler", [32]byte{})
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	original := key(makePlan(true, true))
	if key(makePlan(true, true)) != original {
		t.Fatal("unstable key")
	}
	if key(makePlan(false, true)) == original || key(makePlan(true, false)) == original {
		t.Fatal("profile or binding collision")
	}
	for name, edit := range map[string]func(*BrowserPlan){
		"layout":  func(p *BrowserPlan) { p.FrameLayout.RecordFields[0] = "other" },
		"maximum": func(p *BrowserPlan) { p.MaximumMemoryBytes *= 2 },
		"record":  func(p *BrowserPlan) { p.RecordSchema = "fairyc.browser-frames/v1" },
		"stack":   func(p *BrowserPlan) { p.StackBytes *= 2 },
		"signature": func(p *BrowserPlan) {
			p.library.BrowserFunctions = []cbackend.BrowserFunction{{Symbol: "fairy_step", Result: "i64"}}
		},
	} {
		p := makePlan(true, true)
		edit(&p)
		if key(p) == original {
			t.Fatal(name)
		}
	}
}
