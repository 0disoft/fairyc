package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/target"
)

// A version label alone never admits a source tree.
func reviewedVersion(digest string) string {
	switch digest {
	case "3a1b80856915f5641a492492c843483a49a17237b4184ccfae420fffcf056f33",
		"38975a95985b379b489edbe7e68e4c362192150d861417d70e348af1a00e93e8":
		return "3.27.0"
	case "8cccdf55bd562df7d41eabcc0d9bd8b06e8986cdb30af1c13c1e550fec1b5ed1":
		return "3.30.0"
	}
	return ""
}

func writeProfile(out, digest, instance string, engine cbackend.BrownieEngine) error {
	return writeEngineProfile(out, digest, instance, engine, false)
}

func writeEngineProfile(out, digest, instance string, engine cbackend.BrownieEngine, approvedWeb bool) error {
	version := reviewedVersion(digest)
	language, sdk := 21, sdkstdlib.Version
	if approvedWeb && digest == migratedDigest {
		language, sdk = 24, sdkstdlib.NameFirstVersion
		version = "3.70.0"
	}
	if approvedWeb && digest == nativeDigest {
		version = "3.70.0"
	}
	if version == "" {
		return fmt.Errorf("unreviewed Brownie engine snapshot %s", digest)
	}
	profile := map[string]any{
		"schema": "fairyc.brownie-engine/v1", "target": target.Wasm32Emscripten,
		"version": version, "engineSHA256": digest, "language": language, "sdk": sdk,
		"compiledSDK": instance, "emcc": cdriver.BrowserCompilerVersion,
		"emission": engine,
		"sources":  []string{"host.c", "abi5_runtime.c", "stage0_text_view.c"},
		"inputs": map[string]string{
			"engine.c":           fmt.Sprintf("%x", sha256.Sum256([]byte(engine.Source))),
			"host.c":             "b1b7d4ab01a08db8d3b22c4dab27276f4412eb23790e47b16c96a412eb7e663f",
			"abi5_runtime.c":     "6d9d0d8974a7137f494745d7bd5b967d6b63e512fe376f57026d1e44e376ec88",
			"stage0_text_view.c": "ad4190d9367b69ebcbc37533429478bb1f80987dda18bebe437b8158386d8151",
		},
		"privateDefinitions": []string{"fy_runtime_trap", "fy_runtime_trap_at_v0", "fy_std_text_slice_v0", "fy_std_text_validate_utf8_v0"},
		"compileFlags":       []string{"-O1", "-fno-inline", "-std=gnu11"},
		"linkFlags":          []string{"--no-entry", "-sSTANDALONE_WASM=1", "-sWASM_BIGINT=1", "-sALLOW_MEMORY_GROWTH=0", "-Wl,--stack-first", "-sSTACK_OVERFLOW_CHECK=2"},
		"exports":            []string{"fairy_begin", "fairy_push", "fairy_prepare", "fairy_generation", "fairy_bound", "fairy_event", "fairy_tick", "fairy_roundtrip", "fairy_inputs", "fairy_outputs", "fairy_capacity", "fairy_batch"},
	}
	data, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "engine-profile.json"), append(data, '\n'), 0600)
}
