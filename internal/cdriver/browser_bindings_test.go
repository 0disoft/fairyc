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
		if strings.Contains(d, "class Cell") != (profile.Options.BrowserCells || profile.Options.BrowserRuntime) ||
			strings.Contains(d, "type F32Bits") != profile.Options.BrowserF32Bits ||
			strings.Contains(d, "Frame | false") != profile.Options.BrowserFrames ||
			strings.Contains(d, "fairy_words: (arg0: bigint, arg1: number) => bigint") == profile.Options.BrowserFrames {
			t.Fatal(profile.Name, d)
		}
	}
}
