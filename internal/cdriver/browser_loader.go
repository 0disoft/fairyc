package cdriver

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed browser_inspect.mjs
var browserInspector string

// LoaderSpec selects a closed URL and initialization path. Session code
// comes from the caller's reviewed inputs, never from the module name.
type LoaderSpec struct {
	Module                                      string
	Initialization                              string
	Exports                                     []string
	MemoryBytes, MaximumMemoryBytes, StackBytes int
}

func (s LoaderSpec) body() (string, error) {
	var entry, result string
	switch {
	case s.Module == "fairyc" && s.Initialization == "session":
		entry, result = "export async function load", "openModule(module)"
	case s.Module == "scalar" && s.Initialization == "verified-module":
		entry, result = "async function loadVerifiedModule", "module"
	default:
		return "", fmt.Errorf("unsupported browser loader")
	}
	return browserInspector + "\n" + fmt.Sprintf(`%s(url = new URL("./%s.wasm", import.meta.url)) {
    const response = await fetch(url);
    if (!response.ok) throw Error("wasm fetch failed " + response.status);
    const module = await inspect(new Uint8Array(await response.arrayBuffer()));
    return %s;
}
`, entry, s.Module, result), nil
}

func (s LoaderSpec) Render(session string) ([]byte, error) {
	if s.MemoryBytes <= 0 || s.MaximumMemoryBytes < s.MemoryBytes || s.MemoryBytes%65536 != 0 || s.MaximumMemoryBytes%65536 != 0 || s.StackBytes < 0 || s.StackBytes >= s.MemoryBytes || (s.StackBytes != 0 && len(s.Exports) == 0) {
		return nil, fmt.Errorf("invalid browser loader limits or exports")
	}
	body, err := s.body()
	if err != nil {
		return nil, err
	}
	if s.Exports == nil {
		s.Exports = []string{}
	}
	api, err := json.Marshal(s.Exports)
	if err != nil {
		return nil, err
	}
	pages, maxPages := s.MemoryBytes/65536, s.MaximumMemoryBytes/65536
	header := fmt.Sprintf("const api = %s, pages = %d, maxPages = %d;", api, pages, maxPages)
	if s.StackBytes != 0 {
		header = fmt.Sprintf("const api=%s, pages=%d, maxPages=%d, stackBytes=%d;", api, pages, maxPages, s.StackBytes)
	}
	return []byte(header + "\n" + body + "\n" + session), nil
}

func (p BrowserPlan) loaderSpec() LoaderSpec {
	return LoaderSpec{Module: "fairyc", Initialization: "session", Exports: p.Exports, MemoryBytes: p.MemoryBytes, MaximumMemoryBytes: p.MaximumMemoryBytes}
}
