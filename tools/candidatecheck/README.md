# Private candidate checks

Run from repository root with a fresh output directory under `.cache`.
Use `go run ./tools/candidatecheck <command> -h` for flag spellings.
Commands share a flag parser. Use the arguments for the selected operation.

- `version --output DIR` stamps a private copy of the current CLI metadata.
  `verify-version` additionally takes `--candidate` and `--builder`.
- `native-driver` and `native-probe` take `--candidate`, `--builder` and
  `--output`. Verify the build with `native-fixed-point` and
  `companion-fixed-point` using `--build-receipt FILE --output DIR`.
- `bootstrap` compares two compiler generations using `--seed`, `--builder`,
  `--reference` and `--output`. `bootstrap-lexer` checks framed scanner input.
- `check-cli`, `identified-check`, `loop-control`, `starter-cli`, `cli-metadata`,
  `go-workspaces`, `go-behavior`, `region-workspaces`, `result-flow`,
  `check-cache-cli`, `mixed-cache-cli` and `native-cache-cli` compare CLI results.
  Historical private fixtures use revision 20. Use `--language 21` with
  `identified-check`, `loop-control` or workspace comparisons for the current oracle.
- `module-c`, `sdk-c`, `project-c-parts`, `scanner-c` and `file-tokens-c`
  use Windows MSVC, `--vcvars FILE`, a native `--report FILE`, and `--output DIR`.
  Runtime instrumentation is stored as C test data under `cases`.
- `go run ./tools/candidatefixture <lookup|mixed|artifact|rooted> --output DIR`
  prepares workspaces. Artifact mode additionally needs `--compiler FILE`.
  Windows catalog mode takes `--root DIR --root-bin FILE` and optional `--wide`.

## Historical records

`source-list --output FILE` writes the current main module import closure.
`archive --output DIR` checks 31 dated records against their original commits
in a full Git checkout. The October 11 builders consumed untracked Windows
cache snapshots specific to each revision. Their original versions remain in
Git at the revision and path in `cases/archive.json`. The archive check never
rewrites the reports. It verifies recorded content only. It cannot reconstruct
the missing cache or establish current compiler behavior.

## File and native verification

Run the following commands from the repository root. The compiler, candidate
images and oracle must implement the same private protocol revision. These
checks do not supply or install Windows-only host symbols on Linux.

```sh
go run ./tools/dev/fairyc-lexer-file-oracle .cache/file/tokens.json
go run ./tools/dev/fairyc-lexer-file-oracle --hir .cache/file/hir.json
go run ./tools/candidatecheck file-cli --compiler /path/to/fairyc \
  --reference .cache/file/tokens.json --hir-reference .cache/file/hir.json \
  --receipt .cache/file/receipt.json
go build -o .cache/native-runner ./tools/candidate/fairyc-candidate-c-native
go run ./tools/dev/fairyc-lexer-file-oracle --mir .cache/file/mir.json
go run ./tools/candidatecheck c-files --images /path/to/dev --images /path/to/release \
  --reference .cache/file/mir.json --native-runner .cache/native-runner \
  --receipt .cache/c-files/receipt.json
```

- `file-cli` also accepts `--declarations-reference`, `--names-reference`,
  `--types-reference`, `--modules-reference` and `--mir-reference`. Each takes a
  file from the matching oracle mode. Both profiles use locked builds.
- `nominal`, `nominal-hir` and `nominal-mir` take two repeated `--images`,
  `--reference` and `--receipt`. The matching oracle mode has the same name.
- `c-files --lane` selects scalar (default), nominal, arrays, aggregate-arrays,
  literals, views or mutable. Use one oracle per lane.
- `enums` and `enum-payloads` accept `--phase hir` or `--phase full`, repeated
  `--images` and a receipt. Full verification requires the native runner.
  Full `enums` also requires the `--enum-mir` oracle as `--reference`.
- `foreign-calls` takes repeated images, a native runner, a receipt and
  `--lane scalar|pointer|cast|abi|slot|repr|raw|cstr`. The optional
  `--cli-only` mode records that native execution was not verified.
- `module-program --phase join|program|repr` takes `--compiler` and `--output`.
  The cli, cli-generics, cli-num and cli-process phases additionally use
  two repeated images and a native runner. Use `--language 21` for current
  bootstrap SDK comparisons. Private module inputs use the original pinned
  sources in `internal/sdkstdlib/retained/stage0.90/std`.
- Use [resourcecheck](../../examples/lexer_candidate/resourcecheck/README.md),
  [resultcheck](../../examples/lexer_candidate/resultcheck/README.md) and
  [sdkcheck](../../examples/lexer_candidate/sdkcheck/README.md) for the
  corresponding Fairy C fixture suites.
