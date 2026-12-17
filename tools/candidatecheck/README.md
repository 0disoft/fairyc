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
