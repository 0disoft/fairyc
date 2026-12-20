# Experimental browser target description

Fairy C 3.5 adds opt-in discovery for `wasm32-unknown-emscripten` in
the Go CLI. Both commands work outside a workspace without a toolchain.

```sh
fairyc experimental target-spec wasm32-unknown-emscripten
fairyc capabilities --target wasm32-unknown-emscripten --json
```

The [target description](../../spec/cli/experimental-target-spec-v0.schema.json)
identifies a little-endian ILP32 model. Data and function
pointers, isize, usize, C long and size_t have four-byte layouts. The
fixed-width i64 and u64 scalars remain eight bytes. Function pointer
size alone establishes no calling convention for callbacks. The
return classifier is unavailable and no repr(C) features are admitted.
The planned tool is Emscripten's `emcc`. Installing it does not enable
compilation in this version.

The [detailed capabilities report](../../spec/cli/capabilities-v2.schema.json)
includes an optional `admission` object for this profile. Its
operation flags are independent of maturity and installed tools.

| Field | Browser value | Meaning |
| --- | --- | --- |
| check | true | Language 23 source verification through MIR in v3.7 |
| emitC | false | No C emission for this target |
| linkLibrary | false | No library or Wasm linking |
| hostRun | false | No CLI execution on the current host |
| tool | emcc | Planned compiler and linker driver |
| recordLayout | true | Natural record inspection in v3.6 |
| reason | missing compilation operations | Reason for rejection |

The CLI rejects attempts to use the description for a build plan,
backend check, emission, library build or execution. It never falls back
to a host ABI. Neither WASI nor native LLVM is enabled. The public
`targets` list, unfiltered capabilities and default host selection are
unchanged. Omit the experimental ID to use the existing native workflow.

## Record inspection in 3.6

Run the Go CLI in a language 23 workspace containing only naturally
aligned `@layout(C)` records. The command uses the registered target
model and requires no SDK. Functions, packed records, custom alignment,
`--soa` and `--analyze` are outside this profile.

```sh
(cd spec/fixtures/layout/wasm32 && fairyc layout Frame --target wasm32-unknown-emscripten --json)
```

The [layout response](../../spec/cli/layout-v1.schema.json) reports byte units.
These are the [fixture](../../spec/fixtures/layout/wasm32/src/main.fy) results.

| Record | Size | Alignment | Field offsets in declaration order |
| --- | ---: | ---: | --- |
| Header | 12 | 4 | 0, 4, 8 |
| Frame | 40 | 8 | 0, 4, 16, 24 |
| Sprite | 16 | 4 | 0, 4, 8, 12 |
| Private buffer view | 8 | 4 | 0, 4 |

## Reproduce the ABI check

From the repository root with Emscripten 3.1.69 and Node.js on PATH, run
`go run ./tools/dev/fairyc-wasm-layout`. The tool rejects other emcc versions.
It compiles independent C11 declarations with `-O0 --no-entry`, compares
47 constant expressions using static assertions, then instantiates the
import-free Wasm module with Node. The 51 runtime checks include the
little-endian byte, Frame array stride (40), buffer length and data pointer.
Any disagreement fails the command. Require a passing probe before accepting
changes to this profile. Only the development probe uses the SDK.

The probe exposes a fixed-width unsigned index and result. The view is
private. Its data field stores a linear memory offset. No by-value record,
slice or callback ABI is available. Ordinary compilation remains blocked
pending browser code generation and linking support.

## Target-width checking in 3.7

In a language 23 workspace, run
`fairyc check --target wasm32-unknown-emscripten`. The Go CLI verifies
source and MIR without invoking a C compiler. A successful check establishes
source validity only. Backend checks, emission, linking and execution remain
unavailable. The interpreter serves as an internal arithmetic oracle.

| `usize` expression | wasm32 | 64-bit targets |
| --- | --- | --- |
| `0xffffffff` | 4294967295 | 4294967295 |
| `0x100000000` | Out of range | 4294967296 |
| `1 << 31` | 2147483648 | 2147483648 |
| `1 << 32` | Invalid shift | 4294967296 |
| `1073741824 * 4` | Integer overflow | 4294967296 |
| `~0` | 4294967295 | 18446744073709551615 |

Constant evaluation reports E4303 for invalid arithmetic. An out-of-range
literal in a function reports E1013. At execution, invalid shift counts
trap as `invalid-shift` and unrepresentable products as `integer-overflow`.
The existing value-preserving conversions from u8 and u32 to usize remain
valid. The workspace cache separates target ID and data model in the ABI
profile and checks restored operands against the selected width.
