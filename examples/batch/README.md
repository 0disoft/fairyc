# Experimental batch v3

Compile a language 24 row function to a C11 source bundle. From this
directory, choose one function and one layout per invocation.

```sh
fairyc lock
fairyc experimental emit-batch --locked --target x86_64-linux-gnu --layout aos --export main::move_row
unzip build/batch/x86_64-linux-gnu-aos.zip -d build/move
cc -O3 -std=c11 -Ibuild/move -DSOA=0 -DCULL=0 -DTRAP=0 native.c build/move/batch.c -o build/test
build/test
```

Use `x86_64-windows-msvc` for Windows C11 source. In an x64 developer
prompt with the matching bundle extracted to build/move, run
`cl /std:c11 /O2 /Ibuild/move /DSOA=0 /DCULL=0 /DTRAP=0 native.c build/move/batch.c`.
The zip path is per target and layout. Extract it before changing functions.
Each bundle owns its symbols. Link one per executable or isolated module.

## Contract

The [plan](../../spec/cli/batch-v3.schema.json) and emitted accessors share
the target record layout. Select `aos` (records) or `soa` (one column per
field, consecutive fixed array elements within each row). For N rows,
allocate exactly N times each strideBytes. The byte address of field F at
row i is F.offsetBytes times (1 for aos, N for soa) plus i times F.stepBytes.
All fields are little-endian fixed-width integers or f32, scalars or fixed
arrays. No nested records, pointers, foreign calls or resource-owning
kernels. The first output field must be status of type u32. A nonzero
status rejects the entire operation. The record limit is 4096 bytes and
the plan caps N at 65536 or fewer to bound scratch storage to 8 MiB.

Use one serialized session per instance. Native fy_batch_open returns
a nonzero generation only when idle. Keep it local to that linked instance.
Close before reopening. Generation never wraps. Native callers own both
live, disjoint spans through return. The internal loop reads the input and
writes private scratch directly. Successful nonempty calls swap buffers
once and copy to the supplied destination. Zero rows with empty spans
preserve the last snapshot. Failed calls preserve both snapshot and
destination. Read the last successful result with fy_batch_read.

| Code | Meaning |
| ---: | --- |
| 0 | Success |
| 1 | Stale native session |
| 2 | Invalid length, count or missing span |
| 3 | Overlapping spans |
| 4 | Kernel status |
| 5 | Fairy runtime trap |

For 4 and 5 query fy_batch_row and fy_batch_reason immediately for the
zero-based first failure and status or trap category. The recovery scope
covers compiler-generated Fairy traps during the pure loop. It cannot
recover host faults or an exhausted machine stack.

## Browser

Use target `wasm32-unknown-emscripten`. Inside the extracted directory:

```sh
emcc -std=c11 -O3 --no-entry -fwasm-exceptions -sSUPPORT_LONGJMP=wasm -sMODULARIZE -sALLOW_MEMORY_GROWTH -sMAXIMUM_MEMORY=32MB -sENVIRONMENT=web batch.c -o kernel.mjs
```

Serve batch.mjs, kernel.mjs and kernel.wasm together with the correct
MIME types. Use the checked session API. The Emscripten module is private.

```js
import {createBatch} from './batch.mjs';
const s = await createBatch();
const input = new Uint8Array(new Int32Array([10, 3, -3, 2]).buffer);
const output = new Uint8Array(12);
const result = s.run(s.handle, 1, input, output);
if (!result.code) console.log(new Int32Array(output.buffer)); // 0, 7, 5
const next = s.restart(s.handle);
s.close(next);
```

Pass private Uint8Array views. Invalid JS types, stale or foreign handles
and counts outside u32 throw. Row failures return code, row and reason.
read(handle) returns a copy. grow(handle) requests heap growth up to
32 MiB. Each copy uses the current Emscripten heap. restart invalidates
the old identity and discards the snapshot. Use its returned token.
See [validation](../../VALIDATION.md#experimental-batch-v3) and
[measurements](../../docs/benchmarks/batch-v3-430/README.md).
