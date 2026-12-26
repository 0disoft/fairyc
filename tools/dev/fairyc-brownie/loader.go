package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/cdriver"
)

//go:embed web370-24-loader.json
var loaderReview []byte

//go:embed legacy-loader.mjs
var legacyLoader []byte

type loaderProfile struct {
	Schema, Overlay string
	Modules         []struct{ Module, Initialization, SHA256 string }
}

func renderLoaders(dir string) error {
	var p loaderProfile
	if err := json.Unmarshal(loaderReview, &p); err != nil {
		return err
	}
	var base struct {
		Exports, ScalarExports  []string
		MemoryBytes, StackBytes int
	}
	if err := json.Unmarshal(webReview, &base); err != nil {
		return err
	}
	if p.Schema != "fairyc.brownie-loader/v1" || p.Overlay != hashNative(web24Review) || len(p.Modules) != 2 || base.MemoryBytes != 16<<20 || base.StackBytes != 4<<20 {
		return fmt.Errorf("unreviewed browser limits or overlay")
	}
	for i, m := range p.Modules {
		if m.Module != []string{"fairyc", "scalar"}[i] {
			return fmt.Errorf("invalid module order")
		}
		api, parts := base.Exports, []string{"session.mjs"}
		if m.Module == "scalar" {
			api, parts = base.ScalarExports, []string{"typed-cells.mjs", "scalar-session.js"}
		}
		var session string
		for j, name := range parts {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return err
			}
			if j != 0 {
				session += "\n"
			}
			session += string(data)
		}
		api = append(api, "emscripten_stack_init", "emscripten_stack_get_free", "emscripten_stack_get_base", "emscripten_stack_get_end", "emscripten_stack_get_current", "__set_stack_limits")
		spec := cdriver.LoaderSpec{Module: m.Module, Initialization: m.Initialization, Exports: api, MemoryBytes: base.MemoryBytes, MaximumMemoryBytes: base.MemoryBytes, StackBytes: base.StackBytes}
		data, err := spec.Render(session)
		if err != nil {
			return err
		}
		if hashNative(data) != m.SHA256 {
			return fmt.Errorf("generated %s loader differs from reviewed bytes", m.Module)
		}
		if err = os.WriteFile(filepath.Join(dir, m.Module+".mjs"), data, 0600); err != nil {
			return err
		}
	}
	return nil
}
