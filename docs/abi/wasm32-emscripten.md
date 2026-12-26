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
The experimental library linker uses Emscripten 3.1.69 and Node.js.

The [detailed capabilities report](../../spec/cli/capabilities-v2.schema.json)
includes an optional `admission` object for this profile. Its
operation flags are independent of maturity and installed tools.

| Field | Browser value | Meaning |
| --- | --- | --- |
| check | true | Language 23 source verification through MIR in v3.7 |
| emitC | false | Standalone C emission is unavailable |
| linkLibrary | true | Scalar Wasm libraries in v3.8 |
| hostRun | false | No CLI execution on the current host |
| tool | emcc | Compiler and linker driver |
| recordLayout | true | Natural record inspection in v3.6 |
| reason | missing compilation operations | Reason for rejection |

The CLI rejects attempts to use the description for a build plan,
backend check, standalone emission or execution. It never falls back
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
slice or callback ABI is available. Executable builds remain blocked
for this library-only profile.

## Target-width checking in 3.7

In a language 23 workspace, run
`fairyc check --target wasm32-unknown-emscripten`. The Go CLI verifies
source and MIR without invoking a C compiler. A successful check establishes
source validity only. Backend checks, standalone emission and host execution remain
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

## Browser scalar libraries in 3.8

Use the Go CLI with `emcc` 3.1.69 and `node` on PATH. From the
[example workspace](../../examples/browser_scalar/src/main.fy) run

```sh
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --export main::version=fairy_version --export main::add=fairy_add \
  --release --output build/browser.zip
unzip build/browser.zip -d build/site
```

Serve `build/site` over HTTP. From the browser console on that directory's
page, run the following code.

```js
const {load} = await import("./fairyc.mjs")
const api = await load()
console.log(api.fairy_version(), api.fairy_add(20, 22)) // 1 42
```

The module uses no main, start section, imports or shared memory. Its
linear memory is fixed at 16 MiB including a 1 MiB stack. The build checks
the linked module with Node before publishing the ZIP. The loader repeats
the checks before instantiating and calling `_initialize` once. Only
explicitly selected functions appear on the frozen API object. Memory,
the optional indirect function table and Emscripten stack helpers stay
private to the loader. Each call to `load()` creates a fresh instance.

Use fixed-width integer parameters and results. WebAssembly exposes i32
bits to JS as signed numbers and i64 bits as BigInt. Use `>>> 0` for
unsigned 32-bit results and `BigInt.asUintN(64, value)` for unsigned
64-bit results. Keep arguments in range. Checked arithmetic failures
raise `WebAssembly.RuntimeError`. Discard the instance after a trap.
Records, pointer-based interfaces, foreign calls, threads and native
assembly are outside this scalar profile. Reachable dependencies are
checked from each selected root. Unselected functions are not exported.

The ZIP separates `exports.c`, `fairyc_exports.h`, `fairyc.wasm`,
`fairyc.mjs` and [build.json](../../spec/cli/browser-library-v1.schema.json).
The record captures compiler version, exact arguments, selected symbols,
memory settings and SHA-256 hashes of the four other members. Use a fresh
output path for each build. To roll back, serve the previous matching
loader and Wasm together.

## Frame buffers in 3.9

The experimental `--frame-buffer` profile takes one explicit export named
`fairy_step` with signature `(i32, i32) -> i32`. Each tick calls it once per
record with the previous x and a common delta. The adapter preserves y,
width and height. The call from JS advances all records together. Normal
language 23 ownership and public boundary checks run before C emission.

From [examples/browser_frames](../../examples/browser_frames/src/main.fy)
with the same SDK as the scalar example, run

```sh
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --frame-buffer --export main::step=fairy_step --release --output build/frames.zip
unzip build/frames.zip -d build/site
cp verify.mjs build/site/
```

Serve the site directory over HTTP and run this in the browser console.

```js
const {load} = await import("./fairyc.mjs")
const session = await load()
const first = session.init(new Int32Array([10, 20, 8, 8]))
const next = session.tick(-3, first)
const snapshot = next.copyTo(new Int32Array(4)) // [7, 20, 8, 8]
session.shutdown()
const {verify} = await import("./verify.mjs")
console.log(await verify(await load()))
```

### Lifetime and errors

- `load()` creates an independent session. ABI version 1 accepts 1 through
  65,536 records of four little-endian i32 words. `init(records)` copies the
  input and retains a private seed for recovery. Call it once per session.
- `frame()` returns the current handle with `epoch`, `generation`, `offset`
  and `bytes`. `copyTo(destination)` requires a sufficiently large Int32Array.
  It obtains a fresh view of Wasm memory and checks alignment, byte length
  and bounds. A snapshot belongs to the caller. Handles remain valid only
  until a successful tick, instance replacement or shutdown.
- `tick(delta, expected = session.frame())` writes to the other buffer.
  A stale token or exhausted uint32 generation returns false. Invalid JS
  arguments raise RangeError. Both leave the published frame intact. A
  successful tick publishes the new generation after every record succeeds.
- A Wasm trap discards the instance and invalidates every handle. The loader
  creates a new instance from the compiled module, restores the seed at
  generation 1, increments the epoch and rethrows the trap. Catch it and
  obtain `session.frame()` to continue. No failed tick is replayed. If
  reinitialization fails the session closes.
- `grow(pages)` grows the unshared memory in 64 KiB pages from 16 MiB up to
  32 MiB. It returns the previous page count. `shutdown()` releases the
  instance and seed, returning true for the first initialized shutdown and
  false on repeated calls. Use a fresh session to start again.

### Wasm boundary and measurement

The [build record](../../spec/cli/browser-frames-v1.schema.json) lists
the step function and the generated `fairy_frame_*` functions. The header
describes their signatures. Raw hosts initialize with a record count, copy
the seed into the reported byte range and pass the current generation to
tick. Init and tick return a nonzero generation on success and zero on
rejection. Raw hosts own all view invalidation and instance disposal.
The JS loader keeps memory private and checks handle identity at runtime.

The [browser check](../../examples/browser_frames/verify.mjs) processes
1,000 records for 1,000 ticks before forcing growth and a last-record trap.
Chrome 159 on Ubuntu reported 256 pages, 2,097,152 reserved bytes and
32,000 active bytes at generations 1 and 1,001. The two Wasm arrays are
static. `stats()` reports their capacity and active spans, excluding JS
objects, snapshots and the recovery seed. To return to the scalar API,
omit `--frame-buffer` and deploy the matching loader and Wasm together.

## WebGPU frame validation in 3.10

The [move_x_v1 example](../../examples/webgpu_move_x/README.md) connects
the frame session to a browser-owned WebGPU renderer. It checks signed
integer vertex records, pixel coordinates and trap isolation for the existing
frame ABI. WebGPU is required only for this example's rendering checks.
The scalar and frame library formats are unchanged.

## ABI 5 cell transport in 3.11

The [Brownie cell example](../../examples/brownie_cells/README.md) uses
`--abi5-cells` with the scalar browser library command. It embeds
[closed C11 helpers](../../internal/cbackend/abi5_cells.h) directly into
`exports.c`. The linker accepts these exact scalar C declarations only.

| Symbol | Parameters | Result |
| --- | --- | --- |
| bc5_cell_low | i64 | u32 |
| bc5_cell_high | i64 | u32 |
| bc5_cell_from_words | u32 low, u32 high | i64 |
| bc5_add | i64, i64 | i64 |

Cells carry 64 bits independently of the 32-bit address space. The JS
module adds the named `Cell` export alongside `load` and `inspect`.
The Wasm export list remains explicit. Public ownership checks and MIR
unsafe-site verification still apply. Only the embedded addition uses
modulo-64-bit semantics. Fairy checked integer operations are unchanged.

## Linux and Wasm parity checks

The [parity runner](../../tools/dev/backend-parity.mjs) builds release
executables for Linux AMD64 with `--backend c` and `--backend native`
(LLVM), then loads Emscripten libraries in Node. It uses the same function
bodies and compares each result to an explicit expectation. A Wasm trap
exposes an exception, without a portable native exit code. Each trap
check uses a fresh instance.

| Case | C11 | Linux LLVM | Wasm32 |
| --- | --- | --- | --- |
| i32 addition overflow, division by zero, minimum divided by −1, shift by 32, overflowing left shift | exits 130, 131, 132, 133, 130 | same | five RuntimeError exceptions |
| [f32 arithmetic](../../examples/f32_math/src/main.fy), signed zero, infinities, NaN comparisons, ties and truncation | assertions pass, returns 42 | same | word checks pass with `--f32-bits` |
| Invalid f32 to i32 and u32 conversions, five per type | ten exits 130 | same | ten RuntimeError exceptions |
| [Private f32 record and array](../../examples/f32_storage/src/main.fy) | assertions pass | same | 18 word checks and a bounds trap |
| Two f32 fields in an explicit `@layout(C)` Pair, passed internally | returns 42 | rejects unsupported native ABI type f32 | returns 42 through scalar export |
| f64 identity and zero equality | returns 42 | same | f64 export rejected |
| General f64 addition | rejected | rejected | rejected |

The [record fixture](../../spec/fixtures/layout/wasm32/src/main.fy)
has target-specific pointer and usize widths. Size, alignment and field
offsets below are in bytes. The two Linux backends share the Linux
layout query. The Wasm probe also checks independent C declarations.
These checks do not enable record arguments on the scalar browser ABI.

| Record | Linux AMD64 | Wasm32 |
| --- | --- | --- |
| Header | 24 / 8 / (0, 8, 16) | 12 / 4 / (0, 4, 8) |
| Frame | 56 / 8 / (0, 8, 32, 40) | 40 / 8 / (0, 4, 16, 24) |
| Sprite | 16 / 4 / (0, 4, 8, 12) | 16 / 4 / (0, 4, 8, 12) |

Run from the repository root with Go, GCC, Clang, the native LLVM
toolchain, Emscripten 3.1.69, Node and unzip. The native conversion
traps are exercised by the Go tests. The Node runner requires the real
toolchains and fails when one is missing.

```sh
out=$(mktemp -d)
go build -mod=readonly -o "$out/fairyc" ./cmd/fairyc
node tools/dev/backend-parity.mjs "$out/fairyc"
go run -mod=readonly ./tools/dev/fairyc-wasm-layout
go test -mod=readonly -count=1 ./internal/cli -run 'V25(Traps|RecordInterop)|V31[23].*F32|BrowserF64|V36Browser'
```

## f32 storage in 3.12

Use the language/23 syntax in [f32_storage](../../examples/f32_storage/src/main.fy).
The table describes storage inside a function, including helpers reached
from a browser export. The browser column requires `--f32-bits`.

| Operation | Native C11 | Interpreter | Browser Wasm |
| --- | --- | --- | --- |
| Local, parameter, return, literal and equality | yes | yes | yes |
| Private record with f32 fields, read and assignment | yes | yes | yes |
| Fixed array of 1–4096 f32 values, indexed read and write | yes | yes | yes |
| Shared slice read and exclusive slice write | yes | yes | yes |
| Array or slice as a public browser argument | n/a | n/a | no |

From `examples/f32_storage`, run `fairyc run` for the native assertions.
For the browser, build the same sample with

```sh
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --f32-bits --export main::sample=fairy_sample --output build/sample.zip
```

Extract the archive and place `verify.mjs` beside `fairyc.mjs`. Serve the
directory over HTTP and run `await (await import("./verify.mjs")).verify()`
in the browser console. The verifier checks both neighbors and the updated
element for six input words, then checks the first out-of-bounds read.

An exported f32 argument or result uses one i32 Wasm word. Use `>>> 0`
on the result in JS. The wrapper copies bytes with memcpy, so JavaScript
never converts the payload to a floating-point number. The sample covers
both zeros, the smallest positive subnormal, 6.25, positive infinity and
a quiet NaN with payload 0x412345. This checks data movement only. There
is no guarantee about NaN payloads after arithmetic. This profile adds
no numeric casts, f64 element operations or native static-library ABI types.

## Binary32 arithmetic in 3.13

The [numeric rules](../adr/0605-f32-arithmetic.md) also apply inside
`--f32-bits` libraries. JavaScript arguments and results still carry raw
words. From `examples/f32_math`, run

```sh
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --f32-bits --export main::div=fairy_div --export main::signed=fairy_signed \
  --export main::unsigned=fairy_unsigned --export main::rounded=fairy_rounded \
  --export main::calc=fairy_calc --output build/math.zip
```

Serve the extracted files with [verify.mjs](../../examples/f32_math/verify.mjs)
and call `await (await import("./verify.mjs")).verify()`. The checks include
NaN classification, signed division by zero, independent rounding of a
multiply and add, integer boundaries and invalid conversion traps.

## Projection math in 3.14

The experimental `--f32-bits` profile accepts four direct, explicitly unsafe
C calls supplied by Emscripten. The complete signatures are
`sinf(f32) -> f32`, `cosf(f32) -> f32`, `sqrtf(f32) -> f32` and
`atan2f(f32, f32) -> f32` (y, x). Each must have C linkage and no ownership
annotation. Both reachable-call preflight and C emission check the signatures.
They link into the Wasm module without JavaScript math imports. No other
browser profile gains these calls. Native C and interpreter FFI are unchanged.

The [projection example](../../examples/webgpu_projection/README.md)
documents tolerances, pixel rounding and measurements. Its host passes
integer rectangles to the same WebGPU pipeline as the move_x_v1 fixture.

## Static ABI 5 runtime in 3.15

The experimental `--abi5-runtime` profile links a second C11 translation
unit into the same Wasm module as the Fairy code. The compiler supplies
[the cell codec](../../internal/cbackend/abi5_cells.h) and
[the scalar runtime](../../internal/cbackend/abi5_runtime.c.inc).
There is no input path for user C files or libraries. The four
[3.11 helpers](#abi-5-cell-transport-in-311) and these additional
direct C declarations are the complete allowlist. They have no ownership
annotations and require verified unsafe calls.

| Symbol | Parameters | Result | Behavior |
| --- | --- | --- | --- |
| bc5_sub, bc5_mul | i64, i64 | i64 | Low 64 bits |
| bc5_div, bc5_rem | i64, i64 | i64 | Unsigned quotient or remainder |
| bc5_extend | i64 value, u32 width, u32 sign | i64 | Keep 1–64 low bits, sign extend for nonzero sign |
| bc5_bounded_word | usize | u32 | Exact ILP32 word, internal argument only |
| bc5_width | none | u32 | 1 for scalar dispatch |

A zero divisor or a width outside 1–64 traps before the C operation.
Discard a trapped instance. Brownie must check its own language errors,
signed arithmetic, Fuel and rollback before publishing state. The C
primitives do not implement those policies. No vector lanes, host
clock, cancellation, memory allocation or raw byte buffers are admitted.
This is a scalar runtime component for the web port. It cannot link
Brownie's 64-bit Linux host.c or run the full VM.

The [build record](../../spec/cli/browser-abi5-runtime-v1.schema.json)
identifies both linker inputs. The ZIP adds `abi5_runtime.c` and its
SHA-256 digest to the scalar artifact set. The loader retains the Cell
codec, zero imports, explicit integer exports, 16 MiB fixed unshared
linear memory and 1 MiB stack. The original `--abi5-cells` profile
keeps its four-symbol contract and original bundle format. See the
[reproduction and comparison commands](../../examples/brownie_runtime/README.md).

## Brownie engine integration in 3.16

The [developer adapter](../../examples/brownie_engine/README.md) accepts
reviewed Brownie C ABI 5 engine snapshots. This is a separate build
path from public language 23 projects and the scalar build-lib profiles.
The adapter verifies language 21 engine sources with wasm32 usize semantics.
The generated compiler, verifier, proof analysis, scalar VM, two internal
UTF-8 routines and ABI 5 runtime link into a single import-free module.
The entry points for these private stages are internal to the translation
unit. The JS interface exposes source preparation, a generation-checked
move_x tick and a signed BigInt cell round trip. External bytecode loading
is unsupported. The fixed 16 MiB instance reserves 4 MiB of stack.

Fuel proofs cover VM execution. The synchronous prototype does not enforce
a wall-clock deadline on compilation or execution. Use only trusted input.
No filesystem, network, GPU or host clock imports are supplied.

## Brownie Worker lifecycle in 3.17

The [Worker client](../../examples/brownie_engine/client.mjs) runs each
engine in a separate module Worker. Its host enforces elapsed deadlines
and AbortSignal cancellation by terminating that Worker. Recovery is
explicit and reapproves only the last accepted source and Fuel. Old plan
objects become invalid. Failed ticks are never replayed. A normal Brownie
error event leaves the instance available.

The [build and failure contract](../../examples/brownie_engine/README.md#worker-isolation-in-317)
defines fixed memory and stack settings. The defaults remain 16 MiB and
4 MiB per instance. The inspected stack helpers are private to the loader.
The module has no imports. Rules receive no filesystem, network, GPU,
shared-memory or host-clock capabilities. The plain synchronous adapter
does not enforce wall time.

## Brownie ordered row buffers in 3.18

The [move_x batch contract](../../examples/brownie_engine/README.md#ordered-batches-in-318)
adds an explicit `batchInto` method to the synchronous and Worker adapters.
The private module exports `fairy_inputs`, `fairy_outputs`, `fairy_capacity`
and `fairy_batch`. The loader checks alignment, disjoint ranges, stack
separation and the fixed memory bound. The host supplies no raw pointers.
The two output header words are the completed prefix length and total
Fuel spent. The remaining records are six u32 words each. Failed or
underfunded rows stop execution in input order. A cancelled Worker is
discarded before publishing a result. Keep matching loader, Worker,
client and Wasm artifacts together when deploying or rolling back.
Existing scalar profiles and the default tick path remain available.

## Brownie movement dispatch in 3.19

The [movement example](../../examples/brownie_engine/README.md#movement-dispatch-in-319)
combines two independently approved move_x instances. Its optional grouping
preserves row order and reserves worst-case Fuel per run. Only a successful
whole tick publishes positions. Raw `batchInto` retains its completed-prefix
contract. No Wasm exports or CLI admission rules change. Deploy the matching
`movement.mjs` alongside the 3.19 site. To revert to sequential execution,
omit `grouped` or set it to false.

## Read-only browser build plans in 3.20

From [examples/browser_scalar](../../examples/browser_scalar/src/main.fy):

```sh
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --export main::version=fairy_version --export main::add=fairy_add \
  --release --plan
```

The [plan JSON](../../spec/cli/browser-plan-v1.schema.json) describes the
requested tools, ordered emcc arguments, loader, memory bounds, stack,
exported symbols, ZIP members and the schema of the future build record.
The command checks the workspace, lock policy, ownership, MIR, export
signatures and allowed foreign calls through in-memory C emission.
It does not run tools, check their installation, link, or write files.
Only the actual build verifies the Wasm module and records file hashes.

| Option | Profile | Loader | Maximum memory | Record |
| --- | --- | --- | ---: | --- |
| none | scalar | scalar | 16 MiB | browser-library/v1 |
| --abi5-cells | cells | scalar+cells | 16 MiB | browser-library/v1 |
| --abi5-runtime | runtime | scalar+cells | 16 MiB | browser-abi5-runtime/v1 |
| --frame-buffer | frames | frames | 32 MiB | browser-frames/v1 |
| --f32-bits | f32-bits | scalar | 16 MiB | browser-library/v1 |

Choose at most one profile option. Each starts with 16 MiB including a
1 MiB stack. Only frames permits growth. The separate Brownie engine
adapter has its own stack and build contract.

With `--plan`, an optional `--output` is checked for path syntax only.
Invalid arguments and rejected programs retain the usual build-lib errors
on stderr. To build, remove `--plan` and supply `--output build/browser.zip`.
Existing build commands and archive layouts are unchanged.

## Target-specific numeric SDK in 3.21

A language 23 project can use `std.num` in a wasm32 source check. Try
`fairyc check --target wasm32-unknown-emscripten` with this module:

```fy
use std.num as num

main() -> i32 {
    x := num.i64_from_usize(0xffffffff) catch err { return 2 }
    if x == 4294967295 { return 0 }
    return 1
}
```

All 32-bit unsigned values fit in i64. The reverse conversion reports
`Negative` below zero and `OutOfRange` above 4,294,967,295. The 64-bit
SDK retains the upper bound of 9,223,372,036,854,775,807 for conversion
to i64. A source check does not grant permission to export a Result
through a scalar ABI. Name-first projects may also import the pure f32
[std.engine module](../language/0033-engine-math.md). Other SDK imports remain outside this public
browser profile. The reviewed Brownie adapter has a separate input list.

Name-first projects can use [fixed integer intrinsics](../adr/0613-fixed-integer-intrinsics.md)
in scalar wrappers. Consume checked results directly in the wrapper. The
public signature cannot expose a Result. The two halves of a u64 remain
32-bit words even on wasm32.

The workspace lock identifies the distributed SDK. Compilation keys also
bind the wasm32 SDK implementation to that base instance and SDK version.
Switching back to a native target uses the original source and key.

## Reviewed engine linking in 3.22

The [Brownie build guide](../../examples/brownie_engine/README.md#reviewed-static-archives-in-322)
covers the original two 3.27 snapshots and the approved 3.30.0 snapshot.
The developer adapter supports direct source linking and a tool-built
static wasm32 archive. Both use the same reviewed inputs, fixed C
signatures, checked memory limits and import-free Wasm boundary.
The public language 23 build-lib profiles do not accept external objects
or arbitrary FFI through this route.

## Checked JavaScript bindings in 3.23

From [examples/browser_scalar](../../examples/browser_scalar/src/main.fy):

```sh
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --bindings --export main::add=fairy_add --output build/typed.zip
unzip build/typed.zip -d build/typed
```

The optional flag works with all five browser profiles, including
`--plan`. It adds [bindings.json](../../spec/cli/browser-bindings-v1.schema.json),
`fairyc.d.ts` and the equivalent `fairyc.d.mts` for TypeScript resolution
of `.mjs` imports. The contract lists the exported symbols in build order
and preserves each parameter and result representation before ABI lowering.
A plan lists the intended files without computing hashes or linking.

Serve the matching loader and Wasm over HTTPS or localhost with Web Crypto
available. The checked build also requires Node with global Web Crypto.

```js
import {loadChecked} from "./fairyc.mjs";
const api = await loadChecked();
console.log(api.fairy_add(10, -3)); // 7
```

- `inspectChecked(bytes)` snapshots a Uint8Array, runs the existing module
  checks and resolves the export index through the function and type
  sections. It checks argument and result widths, including the initializer,
  and verifies the Wasm SHA-256 embedded in the loader before instantiation.
- `loadChecked(url?)` fetches the Wasm and applies those checks. Calls
  require exact arity and in-range integers. Supply i64/u64 as BigInt.
  The checked wrapper returns u32/u64 as unsigned values. For f32-bits
  pass an unsigned 32-bit word, including for negative zero and NaNs.
  `F32Bits` is a number alias. Numeric ranges are checked at runtime.
- The frames profile returns the existing frame session and enforces
  handle identity on tick and copy. Its private raw exports describe
  generations, offsets and byte lengths in the contract. They are not
  callable properties of the session.
- Existing `load` and `inspect` preserve their raw behavior. Omit
  `--bindings` to reproduce the original archive layout.

### Verify before deploying

Keep an independent trusted copy of the build's `bindings.json` in your
release records. From the repository root run the following against a
fresh extraction, before importing any JavaScript from it:

```sh
node tools/verify-browser.mjs /trusted/bindings.json /staging/typed
node tools/verify-browser.mjs /trusted/brownie/build.json /staging/brownie
```

The verifier compares the local record with the external copy, then checks
the loader and Wasm hashes. For bindings it also checks both declarations
and build.json. For the separate 3.22 Brownie adapter it checks worker.mjs,
client.mjs and movement.mjs. The latter command needs the matching Brownie
record and site, not a scalar library. The tool reads files without running
the site's code. Hashes detect drift relative to a trusted record. They do
not authenticate the publisher or protect files changed after verification.

Run the opt-in end-to-end checks with Node, emcc 3.1.69, unzip and tsc:

```sh
node tools/check-browser-bindings.mjs /absolute/path/to/fairyc
```

## Local link cache in 3.27

From `examples/browser_scalar`, run both commands with the same toolchain.

```sh
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --export main::add=fairy_add --release --bindings --cache --output build/first.zip
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --export main::add=fairy_add --release --bindings --cache --output build/second.zip
cmp build/first.zip build/second.zip
```

Choose unused output paths. The existing no-overwrite rule applies even on
hits. Without `--cache` the command retains its previous output and build path.
Planning with `--plan` never reads or writes this cache and rejects the flag.

The CLI always checks the source, verifies MIR, emits C and checks the emcc
version. A hit skips the single emcc compile and link invocation. The driver
regenerates the loader, build record and optional declarations, checks all
cached members for equality and runs the 3.23 Node inspection on the Wasm.
Only the regenerated loader runs. With bindings disabled, the signature
check runs in a temporary loader and the delivered API stays unchanged.
A failed restore falls back to compilation. Only a complete, verified
member set is published by a same-directory rename.

This experiment recognizes Linux frozen Emscripten 3.1.69 installations
with a static adjacent `.emscripten` file, matching versioned Clang and
LLVM tools, packaged Clang headers and Binaryen. The key covers the
generated C and header, static runtime, export signatures, arguments,
profile, memory and stack limits, loader and tool identities. Linux device,
inode, size and change time identify local tool and sysroot files. Use a
trusted local filesystem and a private cache. This is not a portable SDK
digest or a signed distribution format. Unsupported layouts, additional
compiler flags such as `EMCC_CFLAGS`, missing inputs or an unavailable
cache cause a normal build. Changes during verification prevent reuse.

The cache lives in `fairyc/wasm-v1` under the user cache directory
(`$XDG_CACHE_HOME` or `~/.cache` on Linux). Each profile has one replaceable
slot per binding mode, limited to 32 MiB each. Switching optimization
levels replaces the slot. Removing this directory discards only cached
results. The generated source is included in the cache.

With `--cache`, the first stdout line reports `hit`, `miss` or `bypass`.
`emcc_version` counts version probes, `compile_link` counts compilation and
link invocations, and `node_verify` counts inspections including a rejected
restore. `cache_bytes` gives the encoded entry size, or zero when no entry
was used or saved. The ordinary library output line follows.

### Local measurement

On Linux AMD64 with Emscripten 3.1.69, run the same CLI with
`--release --bindings` and alternate the order of cached and uncached
builds across 30 pairs after a first build of each kind. Remove the
previous test output before each timed invocation. For `browser_scalar`
export `version` and `add`. For `brownie_runtime` use `--abi5-runtime`
and the nine exports from its build script. In both cases map each
`main::name` to `fairy_name`. Time the process through ZIP publication
and compare the complete bytes outside the timing interval.

| Workspace | First cache fill | Uncached median | Hit median | Entry bytes |
| --- | ---: | ---: | ---: | ---: |
| browser_scalar | 1095 ms | 1266 ms | 408 ms | 16293 |
| brownie_runtime | 1718 ms | 1536 ms | 470 ms | 30521 |

These development measurements included concurrent repository checks.
All 60 hits matched the reference ZIP for their workspace, with one
version probe, no compile/link invocation and one Node verification each.
First fills are single observations. Timing varies with host load and SDK layout.

## Brownie tick deadline in 3.28

The [movement adapter](../../examples/brownie_engine/README.md#whole-tick-deadlines-in-328)
accepts an optional `tickTimeoutMs` in `advance` independently of the
Worker's per-request `timeoutMs`. A single monotonic deadline covers
the full sequence including grouped runs. Timeout rejects the promise
without publishing positions. Direct execution observes the deadline
between calls and before commit. The Wasm ABI and raw batch API are unchanged.

## Frames v2 batch execution in 3.32

From [webgpu_move_x](../../examples/webgpu_move_x/src/main.fy), inspect
the batch ABI without installing Emscripten:

```sh
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --frame-buffer-v2 --export main::move_x_v1=fairy_step --release --plan
```

The [v2 plan](../../spec/cli/browser-plan-v2.schema.json) describes the
linked exports. With Emscripten 3.1.69 and Node, build and check the
[v2 record](../../spec/cli/browser-frames-v2.schema.json) and run the
[batch probe](../../examples/webgpu_move_x/verify-batch.mjs) in a fresh directory:

```sh
fairyc experimental build-lib --target wasm32-unknown-emscripten --cc emcc \
  --frame-buffer-v2 --export main::move_x_v1=fairy_step --release --output build/batch.zip
unzip build/batch.zip -d build/batch
node verify-batch.mjs build/batch
```

Serve the extracted files together. The loader keeps both buffers private.

```js
import {load} from "./fairyc.mjs";
const session = await load();
const first = session.init(Int32Array.of(10, 20, 8, 8, 30, 10, 6, 6));
const next = session.tickBatch(Int32Array.of(-3, 0, 4, 1), first);
if (next) console.log(next.copyTo(new Int32Array(8)));
session.shutdown();
```

Each tick writes exactly N pairs and crosses into Wasm once. The two
consecutive output buffers alternate at a stride of 65,536 × 16 bytes.
The optional expected handle defaults to the current frame. A stale or
foreign handle returns false. Invalid lengths raise RangeError. In 3.32 and 3.33,
copy the last completed frame after a trap and create a fresh session.
Starting in 3.34 the loader [recovers automatically](#frames-v2-trap-recovery-in-334).
Starting in 3.36, [checked bindings and caching](#frames-v2-bindings-and-cache-in-336)
are available for v2. Keep `--frame-buffer` for v1.

Select only one profile. The kernel must be a single exported
`fairy_step(i32, i32) -> i32`. The two axes reuse this checked operation.
The plan uses 16 MiB initial memory, a 1 MiB stack and a 32 MiB limit.

| Buffer | Little-endian signed i32 fields in byte order | Bytes for N records |
| --- | --- | ---: |
| Published or pending | x @ 0, y @ 4, width @ 8, height @ 12 | 16 × N |
| Delta input | dx @ 0, dy @ 4 | 8 × N |
| Absolute input | x @ 0, y @ 4 | 8 × N |

N ranges from 1 through 65,536. Two frames and one shared input area
reserve 2,621,440 bytes at capacity. Host snapshots are separate.
All offsets are four-byte aligned. The function `fairy_frame_input_offset()`
returns a module-owned buffer offset. Each update takes an exact byte length
and the expected generation as u32 words. `fairy_frame_tick_batch` computes
x then y in row order. `fairy_frame_apply_positions` copies the supplied
coordinates directly. Both preserve dimensions. A successful update publishes
the entire frame and returns its new nonzero generation. Reject invalid
inputs with zero before mutation. A trap must never expose a partial frame.
Handles belong to one session, instance and generation. Changes to record
stride or field meaning require a new schema version.

## Frames v2 absolute positions in 3.33

Use `session.applyPositions(positions, expected)` for a completed external
update. Supply one interleaved `Int32Array` of x,y pairs in record order.
Omitting `expected` selects the current handle. The same session can
alternate between deltas and absolute positions. Each successful call
advances the generation, even when positions are unchanged. The absolute
path preserves width and height and never calls the movement kernel.

The [sprite_batch_v2 example](../../examples/sprite_batch_v2/README.md)
decodes signed little-endian 64-bit result cells before submitting a
single batch. Never reinterpret the cells as packed 32-bit coordinates
or submit a partially completed movement result.

## Frames v2 trap recovery in 3.34

The v2 loader keeps a session open after a recoverable Wasm trap. A batch
writes the back buffer and swaps only after the last coordinate succeeds.
On a WebAssembly.RuntimeError the loader retains a view of the published
front, creates a new instance from the same module and copies the front
into its initial frame. No normal update copies a recovery snapshot.
Recovery restores frame records only. Any other module state starts fresh.

The failed update still throws its original error. Never replay it
automatically. Read `session.frame()` for the restored handle. Its epoch
advances while the generation counter starts over. All previous handles
are stale, including handles with a matching generation. Rejected inputs
and mismatched handles do not change the instance or the published frame.

If replacement fails, the session closes and throws an AggregateError
containing the original trap and the recovery error in that order.
The host must explicitly create a new session from a trusted checkpoint.
See the [recovery example](../../examples/sprite_batch_v2/README.md#recovering-a-frame).

## Frames v2 memory and lifetime in 3.35

After initialization, `session.stats()` returns an immutable snapshot
with `epoch`, `generation`, `pages`, `maxPages`, `reservedBytes` and
`activeBytes`. Pages cover the whole non-shared Wasm memory. The byte
counts cover only the two record buffers and the shared input area for
delta or absolute updates. These reserve 2,621,440 bytes, with 40 × N
bytes in use. No raw memory view escapes the session.

`session.grow(count)` takes a positive safe integer in 64 KiB pages and
returns the previous page count. Memory starts at 256 pages and may grow
to 512. The loader rejects requests beyond the limit before calling Wasm.
Growth refreshes the input view and preserves the frame, epoch, generation
and 65,536-record limit. The next update reuses that input view. Trap
recovery creates a fresh 256-page instance and restores only the records.

Expected handles are compared by identity within a session. A foreign
handle is rejected even when its epoch and generation match. After
`shutdown()`, handles are stale, data and memory operations throw and a
repeated shutdown returns false. Closing drops references to the module,
instance and input view. Reclamation timing is up to the JS engine.

## Frames v2 bindings and cache in 3.36

Use `--frame-buffer-v2 --bindings` for a checked JS loader, matching
TypeScript declarations and a [v2 bindings record](../../spec/cli/browser-bindings-v2.schema.json).
The profile and loader are both `frames-v2`. The [plan](../../spec/cli/browser-plan-v2.schema.json)
no longer includes the preview-only `planOnly` field. Use `--plan` without
`--cache` for a read-only preview.

The record describes the raw module signatures. The JS surface returned
by `loadChecked` is a session with version 2, `tickBatch`, `applyPositions`
and the memory and lifetime operations above. The host must keep a trusted
copy of the bindings record outside the deployment and verify the site
before importing its code. The verifier checks the five digests, build
record, memory limits and export list. The checked loader validates the
actual Wasm types and digest before creating a session.

On eligible Linux hosts, `--cache` selects separate slots for frames v1,
frames v2 and each binding mode. The v2 bound key includes the declaration
bytes and schema identity alongside the plan, source, loader and SDK inputs.
Hits still require Node verification and regeneration of the expected files.
See the [sprite example](../../examples/sprite_batch_v2/README.md#checked-bindings-and-cache).

## Frames v2 sprite rendering in 3.37

The [hardware check](../../examples/sprite_batch_v2/README.md#hardware-webgpu-check)
uses a checked session and two 16-byte little-endian sprite records.
Only submit a successfully published frame to the renderer. On overflow,
leave the previous attachment intact and obtain a new handle with
`session.frame()` before redrawing. The example compares GPU records and
pixels after both update modes, after a trap and after recovery. This
optional check is independent of the projection release profile.

## Frame input discovery in 3.38

Use `fairyc capabilities --frame-contract --json` outside a workspace to
read [frame capabilities](../../spec/cli/frame-capabilities-v1.schema.json).
The only optional filter is `--target wasm32-unknown-emscripten`. This
reports the two frame contracts regardless of local SDK installation.

In the [sprite example](../../examples/sprite_batch_v2/README.md#frame-input-discovery),
add `--frame-contract` to a frame profile's `experimental build-lib --plan`.
The [v3 report](../../spec/cli/browser-plan-v3.schema.json) contains
the original build plan under `build` and the selected discovery entry
under `frameContract`. Do not add `--json` to the plan. The contract
option does not apply to scalar libraries or actual builds. Omitting it
keeps the original CLI reports, artifacts and cache inputs.

1. Select the entry by profile key and verify its version. Select an
   update by mode. Check the record count against both inclusive bounds.
2. Initialize N records of `recordBytes` each. All field offsets are
   zero-based bytes relative to one record or input element. Values are
   signed little-endian i32. For updates, compute the byte count from
   `fixedBytes + bytesPerRecord * recordCount` using the numeric fields.
   Never evaluate the formula string as code.
3. For `frames`, pass one signed number to `tick` for all x coordinates.
   For `frames-v2`, pass exactly 2 × N Int32Array elements to `tickBatch`
   or `applyPositions`. The listed axes change and dimensions are preserved.
4. Retain handles only for the current session, instance and generation.
   Growth preserves identity. A successful update, instance replacement
   or shutdown invalidates earlier handles. Failed ticks are never replayed.
   A trap restores initial records in v1 and the last published records in v2.

Register the frame capabilities schema and browser plan schemas v1 and v2
by their declared IDs before validating the v3 report. The
[contract check](../../tools/web-release/check-frame-contract.mjs) demonstrates
discovery, validation and execution against both real modules.

## Browser diagnostics in 3.39

For browser `experimental build-lib`, opt in with `--diagnostics-json`.
On failure, parse the [single JSON object](../../spec/cli/browser-diagnostic-v1.schema.json)
on stderr and check the process exit status. Do not parse the human
message or hint to select a recovery path. Success retains the existing
stdout format. The `--plan` command already returns JSON. Do not add
`--json`. Without the option the CLI retains its text errors and usage.

| Code | Exit | Action |
| --- | ---: | --- |
| EXPORT_FORMAT | 2 | Use module::function=C_symbol |
| PROFILE_CONFLICT | 2 | Choose one profile flag |
| FRAME_EXPORT | 6 | Map exactly one function to fairy_step |
| MISSING_EXPORT | 6 | Check the source module and function name |
| FRAME_SIGNATURE | 6 | Compare the verified signature with (i32, i32) → i32 |
| INVALID_INVOCATION | 2 | Correct command options |
| SOURCE_ERROR | 3 | Resolve workspace diagnostics |
| BUILD_FAILURE | 6 | Inspect the build or toolchain failure |
| COMMAND_FAILURE | other | Inspect the reported command failure |

The first five codes include `actual` and `expected`. All reports include
`schema`, `code`, `exitCode`, `message` and `hint`. A new plan validates
the corrected input without invoking a linker. See the [automation example](../../examples/sprite_batch_v2/README.md#automated-browser-builds).

## Frames v2 candidate validation in 3.40

The [consumer handoff](../ops/v3.40.0-brownie-handoff.md) covers the
signed ABI 5 cell conversion and whole-frame publication. See the
[profile comparison](../benchmarks/frames-v2-340/README.md) before
choosing between a shared X shift and independent XY updates.

## Experimental language 24 byte and text projection

Language 24 with SDK 2.2.0 can import `std.bytes` and `std.text` for
read-only operations such as UTF-8 validation. Export signatures remain
restricted. Reachability starts at the exports and includes implicit
cleanup. Region allocation and calls to unapproved foreign symbols
(including buffer release) reject the reachable path. Unused functions
do not grant permission to call their dependencies.

For the reviewed Brownie 3.70 engine only, the installed adapter can use
[the language 24 overlay](../../tools/dev/fairyc-brownie/web370-24.json)
with the unchanged language 21 host review. This pins the migrated tree,
lock and projected SDK after excluding the unused vector dependency.
The original lock still identifies the complete SDK. This does not admit
arbitrary vector imports or qualify a paired native and browser release.
See [validation](../../VALIDATION.md#language-24-browser-rehearsal).

The [paired rehearsal](../../VALIDATION.md#paired-brownie-language-24-rehearsal)
links the migrated engine for native, scalar reference and browser execution.
It uses a verification-only SDK in a new directory. The original language 21
SDK and its deployment pointer are unchanged.

## Reviewed loader generation in 4.43

The [generated profile](../../tools/dev/fairyc-brownie/web370-24-loader.json)
pins the existing language 24 overlay and the exact two output loader
digests. The installed adapter accepts only the embedded reviews with
a matching independent digest. The profile inherits the base engine
contract, Emscripten 3.1.69 flags, host inputs, export lists, fixed
16 MiB non-shared memory and 4 MiB stack. It grants no Wasm imports.

The ordinary browser planner and the adapter use the same loader
generator. The movement module loads `fairyc.wasm` and opens a session.
The scalar module loads `scalar.wasm` and gives the verified module to
the typed cell and session implementation. Both expose the existing
`inspect` and `load` entry points. The generated path assembles the
inspector and initialization code directly. It never searches a JS
function body for text to replace.

The original reviews for language 21 and 24 retain the frozen loader
and compatibility driver. Use the original review and corresponding
digest in a fresh output directory to roll back. Keep each complete
asset set together. The adapter and review identifiers in the build
receipt identify provenance and can differ for identical executable
assets. An identical loader hash alone does not prove Wasm parity.

See [the Worker study](../../VALIDATION.md#generated-loader-and-worker-study)
for the separate functionality, performance and acceptance decisions.
The study never changes scheduling or grants deployment approval.
