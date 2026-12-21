package cdriver

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

const frameBindingsV2 = "fairyc.browser-bindings/v2"

//go:embed browser_checked.mjs
var checkedAPI string

func (p *BrowserPlan) EnableBindings() {
	if p.bindings {
		return
	}
	p.bindings = true
	p.Files = append(p.Files, "bindings.json", "fairyc.d.ts", "fairyc.d.mts")
}

func (p BrowserPlan) checkedLoader(wasm []byte) (string, error) {
	signatures, err := json.Marshal(p.library.BrowserFunctions)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("\nconst signatures=%s, frameSession=%t, wasmDigest=%q;\n%s", signatures, p.library.Browser.Options.BrowserFrames || p.library.Browser.Options.BrowserFramesV2, fmt.Sprintf("%x", sha256.Sum256(wasm)), checkedAPI), nil
}

func (p BrowserPlan) addBindings(files map[string][]byte) error {
	decl := p.declarations()
	files["fairyc.d.ts"], files["fairyc.d.mts"] = decl, decl
	hashes := map[string]string{}
	for _, name := range []string{"fairyc.wasm", "fairyc.mjs", "fairyc.d.ts", "fairyc.d.mts", "build.json"} {
		hashes[name] = fmt.Sprintf("%x", sha256.Sum256(files[name]))
	}
	schema := "fairyc.browser-bindings/v1"
	if p.library.Browser.Options.BrowserFramesV2 {
		schema = frameBindingsV2
	}
	data, err := json.MarshalIndent(map[string]any{
		"schema": schema, "target": p.Target, "profile": p.Profile, "loader": p.Loader,
		"functions": p.library.BrowserFunctions, "sha256": hashes,
	}, "", "  ")
	if err != nil {
		return err
	}
	files["bindings.json"] = append(data, '\n')
	return nil
}

func tsWord(kind string) string {
	switch kind {
	case "i64", "u64":
		return "bigint"
	case "f32-bits":
		return "F32Bits"
	}
	return "number"
}

func (p BrowserPlan) declarations() []byte {
	var b strings.Builder
	b.WriteString(`export function inspect(bytes: Uint8Array): Promise<WebAssembly.Module>;
export function inspectChecked(bytes: Uint8Array): Promise<WebAssembly.Module>;
export function load(url?: URL | string): Promise<API>;
export function loadChecked(url?: URL | string): Promise<API>;
`)
	batch := p.library.Browser.Options.BrowserFramesV2
	if batch || p.library.Browser.Options.BrowserFrames {
		b.WriteString(`export interface Frame {
  readonly epoch: number;
  readonly generation: number;
  readonly offset: number;
  readonly bytes: number;
  copyTo(destination: Int32Array): Int32Array;
}
export interface API {
`)
		if batch {
			b.WriteString(`  readonly version: 2;
  readonly capacity: number;
  init(records: Int32Array): Frame;
  frame(): Frame;
  tickBatch(deltas: Int32Array, expected?: Frame): Frame | false;
  applyPositions(positions: Int32Array, expected?: Frame): Frame | false;
  grow(pages: number): number;
  stats(): Readonly<{epoch: number; generation: number; pages: number; maxPages: number; reservedBytes: number; activeBytes: number}>;
  shutdown(): boolean;
}
`)
			return []byte(b.String())
		}
		b.WriteString(`  readonly version: 1;
  readonly capacity: number;
  init(records: Int32Array): Frame;
  frame(): Frame;
  tick(delta: number, expected?: Frame): Frame | false;
  grow(pages: number): number;
  stats(): Readonly<{epoch: number; generation: number; pages: number; reservedBytes: number; activeBytes: number}>;
  shutdown(): boolean;
}
`)
		return []byte(b.String())
	}
	if p.library.Browser.Options.BrowserF32Bits {
		b.WriteString("export type F32Bits = number;\n")
	}
	if p.library.Browser.Options.BrowserCells || p.library.Browser.Options.BrowserRuntime {
		b.WriteString(`export class Cell {
  constructor(signed: bigint);
  static fromWords(low: number, high: number): Cell;
  static fromBytes(bytes: Uint8Array): Cell;
  readonly i64: bigint;
  readonly low: number;
  readonly high: number;
  toBytes(): Uint8Array;
}
`)
	}
	b.WriteString("export interface API {\n")
	for _, fn := range p.library.BrowserFunctions {
		params := make([]string, len(fn.Parameters))
		for i, kind := range fn.Parameters {
			params[i] = fmt.Sprintf("arg%d: %s", i, tsWord(kind))
		}
		fmt.Fprintf(&b, "  readonly %s: (%s) => %s;\n", fn.Symbol, strings.Join(params, ", "), tsWord(fn.Result))
	}
	b.WriteString("}\n")
	return []byte(b.String())
}
