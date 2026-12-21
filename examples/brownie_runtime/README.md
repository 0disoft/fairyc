# Brownie ABI 5 scalar runtime

From a clean Fairy C checkout on Ubuntu with Go, Emscripten 3.1.69,
Node.js and unzip on PATH, run the following commands. The example uses
language 23 and wasm32-unknown-emscripten. It has no SDK module imports.
The reference checkout continues to use its Linux language 21 sources.

```sh
go build -o /tmp/fairyc-315 ./cmd/fairyc
cd examples/brownie_runtime
FAIRYC=/tmp/fairyc-315 sh build.sh
```

[build.sh](build.sh) invokes experimental build-lib with `--abi5-runtime`
and nine explicit exports. Use a fresh output path. The compiler bundles
its reviewed C input with the generated C and links both using the
arguments recorded in build/site/build.json. [measure.mjs](measure.mjs)
checks all five artifact hashes and runs [verify.mjs](verify.mjs).
For Chrome, serve build/site over localhost or HTTPS with JavaScript MIME
types and run `await (await import("./verify.mjs")).verify()` in the console.
To roll back, replace the entire site with a previous matching build.

The public interface uses i64 BigInts or unsigned 32-bit words. The Cell
codec preserves eight little-endian bytes including the sign bit. See the
[signature list and trap contract](../../docs/abi/wasm32-emscripten.md#static-abi-5-runtime-in-315).
The checks exercise 100 input pairs, all extension widths, 32-bit boundary
words and five invalid calls on fresh instances. This example has no
compiler, verifier, Fuel accounting, transaction state or VM loop.

## Optional reference comparison

With a local Brownie C checkout, compare 1,024 deterministic input rows
against its actual cell_codec.h. Only valid nonzero divisors and widths
are sent to the native codec. The reference header supplies the arithmetic
oracle independently of the Fairy C runtime.

```sh
CC=gcc node compare.mjs /path/to/browniec
CC=clang node compare.mjs /path/to/browniec
```

Verified with Brownie C commit `93b28795532d44d95ab1a71d171d80329c2be885`.
The reference header SHA-256 was
`730a9a06822c2099f39eea6c350604f6356c735a3988f265c3b392b9f5ac0161`.
The release example used runtime SHA-256
`6d9d0d8974a7137f494745d7bd5b967d6b63e512fe376f57026d1e44e376ec88`
and Wasm SHA-256
`72e09f5b11956287c09b596a57bdb4e5c7d86db042c79e05ac06835267af3250`.
