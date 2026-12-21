# Brownie move_x engine for wasm32

This integration compiles Brownie rule **source at runtime**. One Wasm
instance contains the Fairy implementation of the compiler, verifier,
Fuel analysis, register allocation and VM. The reviewed C host manages
private plan slots. No external bytecode or user-provided C runtime is
accepted. This prototype is scoped to the move_x_v1 contract.

## Build and compare

Use Ubuntu x86-64, Go, Emscripten 3.1.69, Node.js and an existing Brownie
ABI 5 Linux SDK build from Brownie C commit
`714e275e34ef5f4ca08988a09b0e5843d84c6736`. The SDK build stages an
`engine` source directory beside `sdk`. Run from the Fairy C root with a
fresh output path. The Brownie checkout stays read-only.

```sh
sdk=$(realpath ../browniec/build/sdk5)
sh examples/brownie_engine/build.sh "$sdk/../engine" /tmp/brownie-web
sh examples/brownie_engine/compare.sh "$sdk" /tmp/brownie-web
```

The build invokes the [Go adapter](../../tools/dev/fairyc-brownie/main.go)
then emcc. It runs the Node checks automatically. The comparison command
builds the SDK's own move_x_v1.c against libbrownie.so.5, reads the same
.brc file into Wasm and compares both complete events. The expected
Linux library SHA-256 is
`c61ada6a36f6d12cbd4c8bba1ea16b3b438c8f1c9ed9963cef72e150db7b0e1f`.
Verify the source snapshot before rebuilding with
`(cd "$sdk/../engine" && LC_ALL=C sh -c 'sha256sum fairy.toml src/*.fy' | sha256sum)`.
Its digest must be
`3a1b80856915f5641a492492c843483a49a17237b4184ccfae420fffcf056f33`.
An upstream source change requires reviewing the adapter and pin together.

The web build uses language 21 and SDK 2.0.0 only for this pinned source.
It drops the unused Linux vec import and omits the unreachable LP64
upper-bound test in a private copy of std::num.i64_from_usize. All wasm32
usize values fit i64. Semantic checks and MIR verification still run.
The standard browser CLI keeps its language 23 admission policy.

## Browser

Serve only fairyc.mjs, fairyc.wasm and verify.mjs from the output directory
on localhost with JavaScript and Wasm MIME types. From the site root run
`await (await import("./verify.mjs")).verify()` in a browser console.
For application code use the matching loader and module as a pair.

```js
import {load} from "./fairyc.mjs";
const engine = await load();
const plan = engine.prepare("rule move_x(x: i32, dx: i32): i32 {\n    return x + dx\n}\n", 5);
if (plan.status === 0) console.log(engine.tick(plan.generation, 10, -3));
```

The source is bounded to 65,536 UTF-8 bytes. Preparation checks the exact
name, two i32 fields and i32 result, freezes the verified program, proves
the upper bound for 16 input bytes and checks it against the requested
Fuel (1 to 16,000,000). Only successful approval changes the active slot
and generation. Status codes 1, 2, 3 and 4 indicate invalid ABI or arguments,
limits, compilation failure and denied approval. A rejected tick throws.
On a rule error the caller retains the original x. Treat a Wasm trap as
terminal and discard the instance. Deploy or roll back complete bundles.

| Fixture | x after tick | Error | Byte offset | Fuel |
| --- | ---: | ---: | ---: | ---: |
| 10, −3 | 7 | 0 | 0 | 5 |
| 2147483647, 1 | 2147483647 | 6 | 49 | 4 |

The offset depends on the exact source bytes. Checks also cover a rejected
4-Fuel replacement, malformed source, wrong rule name, subtraction, stale
generations, independent instances and 64-bit cell transport.

## Limits

The host uses scalar width 1, fixed private storage, 16 MiB non-shared
memory and a 4 MiB stack. The stack reservation is a build choice, not a
peak measurement. Work polls are logical counters. There is no asynchronous
cancellation, wall-clock timeout, Worker recovery or bulk public API.
Use trusted source only. The pinned build uses -O1 -fno-inline because
unoptimized code exceeded the JS engine's Wasm local count limit.
See build.json for the actual export list, linker command and input/output
hashes, and host.c for the checked plan handoff.
