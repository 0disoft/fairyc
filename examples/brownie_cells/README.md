# Brownie ABI 5 cell handoff

This language 23 example checks numeric transport in an import-free Wasm
module. It runs [Fairy C wrappers](src/main.fy) over four static C helpers.
The Brownie compiler, bytecode verifier, interpreter, fuel and host services
are outside this example. Keep Brownie's native compiler pin unchanged.

## Reproduce

Build the Go CLI from a clean Fairy checkout. Save its identity with the
bundle, including the full Git revision and `modified: false`. The
`language` line in the CLI version describes the bundled SDK. The example
manifest selects `fairyc-language/23`.

From the Fairy repository root with Emscripten 3.1.69, Node.js and a native
C compiler on PATH, run the following in a fresh directory.

```sh
root=$PWD
work=$(mktemp -d)
go build -o "$work/fairyc" ./cmd/fairyc
cp -r examples/brownie_cells/. "$work/"
cd "$work"
./fairyc --version > compiler.txt
go version
emcc --version
node --version
./fairyc lock
./fairyc check --target wasm32-unknown-emscripten
./fairyc ffi-check main --header "$root/internal/cbackend/abi5_cells.h" --ownership-report --strict --json
./fairyc experimental build-lib --locked --release --target wasm32-unknown-emscripten \
  --cc emcc --abi5-cells --export main::echo=fairy_echo \
  --export main::low=fairy_low --export main::high=fairy_high \
  --export main::join=fairy_join --export main::add_bits=fairy_add \
  --output build/cells.zip
unzip build/cells.zip -d site
cp verify.mjs site/
node --input-type=module -e 'import {verify} from "./site/verify.mjs"; import {readFileSync} from "node:fs"; console.log(await verify("data:application/wasm;base64," + readFileSync("site/fairyc.wasm").toString("base64")))'
```

For a browser run, serve `site` on localhost with JavaScript MIME types.
From the site root in the console use `await (await import("./verify.mjs")).verify()`.
The loader checks imports, exports, start section and memory before
instantiation. The bundle uses the scalar library format, 16 MiB fixed
unshared memory, a 1 MiB stack and no JS imports. See `build.json` for
the exact emcc arguments and artifact hashes. Deploy the matching loader
and Wasm together.

## Byte contract

The loader exports a separate `Cell` class. Use `Cell.fromBytes(bytes)`
on exactly eight Uint8Array bytes, or `Cell.fromWords(low, high)` on
two unsigned 32-bit numbers. The low word comes first. Read `.i64` as
a signed BigInt. Use `new Cell(i64).toBytes()` for an independent
little-endian snapshot. A Wasm u32 result needs `>>> 0` at the JS boundary.
Never convert an entire 64-bit value to Number. Two cells in a packet
must be sliced separately. A four-i32 GPU record has its own frame ABI.

[Verification](verify.mjs) compares the direct i64 carrier and the word
codec for zero, bits 31 and 32, 2^53 + 1, INT64_MAX, the top bit,
0x89abcdef01234567 and all ones. It checks that
`0a00000000000000 fdffffffffffffff` produces `0700000000000000`.
The raw addition wraps modulo 2^64, including −1 + 1 → 0. A Brownie VM
must still enforce its checked arithmetic and error semantics.

## Caller review and scope

When Brownie is checked out next to Fairy, repeat the header check with
`"$root/../browniec/tools/abi5/cell_codec.h"`. For independent caller
evidence, point `prior` at the CLI built from Fairy commit
`0de02e47a0c2cc8478b794752a70f810c4a19e8b` and use the same example workspace.

```sh
"$prior" ownership-diff --callers . > before.json
./fairyc ownership-diff --callers . > after.json
./fairyc ownership-diff --callers before.json after.json
```

The four scalar call sites should be compatible. This compares the
declarations and obligations of the example. The earlier CLI rejects
linking reachable foreign functions for this target. To return to the
ordinary scalar profile, omit `--abi5-cells` and select only `main::echo`.

The profile does not admit arbitrary C objects, pointers as cells, ABI 3
uintptr_t helpers, language 21 browser builds, other VM primitives or
frame-buffer exports. Subtraction, multiplication, division, remainder,
extension and bounded guest indices still need separate VM integration.
