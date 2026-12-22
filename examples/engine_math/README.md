# Engine math and four-row batches

The [example](src/main.fy) checks the [std.engine module](../../internal/sdkstdlib/namefirst/optional/std/engine.fy)
and exports flat data-parallel kernels. The integration row uses updated
velocity for position. The transform row applies a fixed affine map to
independent points. Import the SDK with `use std.engine as engine` for
general row-major transforms, matrix composition and six-plane culling.

From this directory with a development compiler on PATH:

```sh
fairyc lock
fairyc build --backend native --release
./build/engine-math
fairyc experimental emit-batch --target x86_64-linux-gnu --layout soa --export main::integrate --locked
fairyc experimental emit-batch --target wasm32-unknown-emscripten --layout soa --export main::transform --locked --simd128
```

Use the [batch host API](../batch/README.md). The default path is
`build/batch/<triple>-<layout>.zip`. Explicit modes append `-scalar`
or `-simd128` before .zip. Keep the header and source together. A
candidate header defines FY_BATCH_LANES as 4 or 1. An absent macro
means the ordinary scalar bundle. Always use `-ffp-contract=off` and
default IEEE rounding. Pass `-msimd128` to emcc for a vector bundle.
Do not enable fast math or relaxed SIMD. Deploy the scalar bundle to
clients lacking SIMD128. The two variants have the same field plan.

## Reproduce

Use Linux x86-64 with cc, objdump, unzip, Emscripten, Binaryen wasm-dis
and Node. Use a new absolute output path.

```sh
FAIRYC=/absolute/path/to/fairyc sh verify.sh /absolute/new/directory
```

The harness inspects emitted instructions, compares finite output bits
and NaN classifications, checks a multiply-add rounding witness, and
covers 0 through 8, 15 through 17, 1000, 65535 and 65536 rows.
It measures both variants in alternating order. Review the qualification
flags in the [report](../../docs/benchmarks/engine-460/README.md).
The runner does not change compiler defaults.
