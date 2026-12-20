# Experimental browser target description

Fairy C 3.5 adds opt-in discovery for `wasm32-unknown-emscripten` in
the Go CLI. Both commands work outside a workspace without a toolchain.

```sh
fairyc experimental target-spec wasm32-unknown-emscripten
fairyc capabilities --target wasm32-unknown-emscripten --json
```

The [target description](../../spec/cli/experimental-target-spec-v0.schema.json)
identifies a provisional little-endian ILP32 model. Data and function
pointers, isize, usize, C long and size_t have four-byte layouts. The
fixed-width i64 and u64 scalars remain eight bytes. Function pointer
size alone establishes no calling convention for callbacks. The
return classifier is unavailable and no repr(C) features are admitted.
The planned tool is Emscripten's `emcc`. Installing it does not enable
compilation in this version.

The [detailed capabilities report](../../spec/cli/capabilities-v2.schema.json)
includes an optional `admission` object for this profile. Its four
operation flags are independent of maturity and installed tools.

| Field | Browser value | Meaning |
| --- | --- | --- |
| check | false | Target-specific source checking is unavailable |
| emitC | false | No C emission for this target |
| linkLibrary | false | No library or Wasm linking |
| hostRun | false | No CLI execution on the current host |
| tool | emcc | Planned compiler and linker driver |
| reason | description only with missing operations | Reason for rejection |

The CLI rejects attempts to use the description for a build plan,
backend check, emission, library build or execution. It never falls back
to a host ABI. Neither WASI nor native LLVM is enabled. The public
`targets` list, unfiltered capabilities and default host selection are
unchanged. Omit the experimental ID to use the existing native workflow.

Before any compilation path is admitted, compare the model with compiled
C layout probes and check target-width semantics across constant folding,
execution and cached artifacts. The description alone provides no such
evidence.
