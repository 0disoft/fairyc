# Candidate SDK contracts

Run these commands from the repository root.

```sh
go run ./tools/candidate/fairyc-candidate-sdk-embed --contracts-json
go run ./tools/candidate/fairyc-candidate-sdk-embed --check examples/lexer_candidate/src
```

The JSON array describes the current candidate SDK including Vec. Each declaration
has a stable rule ID, module, function, linker symbol, ordered parameter types,
result, declared effects and admitted targets. Target admission describes a
compiler contract. Execution requires separate native evidence.

For an SDK update, review the owning declarations under `internal/sdkstdlib`.
Append new linker symbols to `ruleSymbols` in `internal/candidatesdk/contracts.go`.
Keep existing numbers stable. Review type mappings, record layouts, target
admission and the implementations of the corresponding runtime functions.
The generator rejects unsupported mappings and incompatible retained signatures.

```sh
go run ./tools/candidate/fairyc-candidate-sdk-embed --write examples/lexer_candidate/src
go run ./tools/candidate/fairyc-candidate-sdk-embed --check examples/lexer_candidate/src
go test ./internal/candidatesdk ./tools/candidate/fairyc-candidate-sdk-embed
cd examples/lexer_candidate
fairyc lock
fairyc check --locked
fairyc test --native --file tests/sdk_generated_rules.fy --locked
```

The ten source literal files retain the stage0.90 snapshot. Only the marked
block of `sdk_file_rules.fy` is generated from the current SDK. Module ownership,
source hashes and exact extern declaration positions are checked independently.
The generator never writes the reviewed authority pins.

The text emitter tests read the pinned text and bytes modules from the first
two program arguments. Run from the repository root on Linux AMD64 with GCC.

```sh
sdk="$PWD/internal/sdkstdlib/retained/stage0.90/std"
cd examples/lexer_candidate
fairyc test --native --file tests/module_unit_c_text.fy --locked --json --capture-output --timeout-seconds 60 -- "$sdk/text.fy" "$sdk/bytes.fy"
```
