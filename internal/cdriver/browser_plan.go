package cdriver

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/target"
)

// BrowserPlan describes a verified emission before any external tools run.
// Only the serialized projection is public. Execution uses the same inputs.
type BrowserPlan struct {
	Schema             string       `json:"schema"`
	Target             target.ID    `json:"target"`
	Profile            string       `json:"profile"`
	RecordSchema       string       `json:"recordSchema"`
	Compiler           string       `json:"compiler"`
	Emcc               string       `json:"emcc"`
	Verifier           string       `json:"verifier"`
	Loader             string       `json:"loader"`
	MemoryBytes        int          `json:"memoryBytes"`
	MaximumMemoryBytes int          `json:"maximumMemoryBytes"`
	StackBytes         int          `json:"stackBytes"`
	Exports            []string     `json:"exports"`
	Arguments          []string     `json:"arguments"`
	Files              []string     `json:"files"`
	PlanOnly           bool         `json:"planOnly,omitempty"`
	FrameLayout        *FrameLayout `json:"frameLayout,omitempty"`

	library       cbackend.CABILibrary
	bindings      bool
	loaderAPI     string
	runtimeSource []byte
}

func PlanBrowserLibrary(library cbackend.CABILibrary, release bool) BrowserPlan {
	p := BrowserPlan{
		Schema: "fairyc.browser-plan/v1", Target: target.Wasm32Emscripten,
		Profile: library.Browser.Name, RecordSchema: "fairyc.browser-library/v1",
		Compiler: "emcc", Emcc: BrowserCompilerVersion, Verifier: "node",
		Loader: "scalar", loaderAPI: scalarAPI,
		MemoryBytes: browserMemory, MaximumMemoryBytes: browserMemory, StackBytes: browserStack,
		Exports: library.ExportedSymbols, library: library,
		Files: []string{library.HeaderName(), "fairyc.wasm", "exports.c", "fairyc.mjs", "build.json"},
	}
	options := library.Browser.Options
	if options.BrowserCells || options.BrowserRuntime {
		p.Loader, p.loaderAPI = "scalar+cells", scalarAPI+cellAPI
	}
	if options.BrowserRuntime {
		p.RecordSchema = "fairyc.browser-abi5-runtime/v1"
		p.runtimeSource = []byte(cbackend.ABI5RuntimeSource())
		p.Files = append(p.Files, "abi5_runtime.c")
	}
	if options.BrowserFrames {
		p.Loader, p.loaderAPI = "frames", frameAPI
		p.RecordSchema = "fairyc.browser-frames/v1"
		p.MaximumMemoryBytes = 2 * p.MemoryBytes
	}
	if options.BrowserFramesV2 {
		p.Schema, p.RecordSchema = "fairyc.browser-plan/v2", "fairyc.browser-frames/v2"
		p.Loader, p.loaderAPI, p.PlanOnly = "frames-v2", "", true
		p.MaximumMemoryBytes = 2 * p.MemoryBytes
		p.FrameLayout = frameLayoutV2()
		p.Exports = []string{"fairy_step", "fairy_frame_version", "fairy_frame_capacity", "fairy_frame_init", "fairy_frame_offset", "fairy_frame_bytes", "fairy_frame_generation", "fairy_frame_input_offset", "fairy_frame_tick_batch", "fairy_frame_apply_positions", "fairy_frame_shutdown"}
	}
	opt := "-O1"
	if release {
		opt = "-O2"
	}
	growth := "0"
	if p.MaximumMemoryBytes > p.MemoryBytes {
		growth = "1"
	}
	p.Arguments = []string{
		"-std=c11", opt, "--no-entry", "-sSTANDALONE_WASM=1", "-sWASM_BIGINT=1",
		"-sERROR_ON_UNDEFINED_SYMBOLS=1", "-sALLOW_MEMORY_GROWTH=" + growth,
		fmt.Sprintf("-sINITIAL_MEMORY=%d", p.MemoryBytes), fmt.Sprintf("-sSTACK_SIZE=%d", p.StackBytes),
		"-sEXPORTED_FUNCTIONS=_" + strings.Join(p.Exports, ",_"),
	}
	if growth == "1" {
		p.Arguments = append(p.Arguments, fmt.Sprintf("-sMAXIMUM_MEMORY=%d", p.MaximumMemoryBytes))
	}
	p.Arguments = append(p.Arguments, "exports.c")
	if p.runtimeSource != nil {
		p.Arguments = append(p.Arguments, "abi5_runtime.c")
	}
	p.Arguments = append(p.Arguments, "-o", "fairyc.wasm")
	return p
}
