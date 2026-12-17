# Tagged value checks

Run from the repository root. Use a fresh receipt directory per suite.

```sh
go run ./examples/lexer_candidate/resultcheck types --images /path/to/candidate --receipt .cache/types/receipt.json
go run ./examples/lexer_candidate/resultcheck result --images /path/to/candidate --native-runner .cache/native-runner --receipt .cache/result/receipt.json
```

Select `types`, `patterns`, `hir`, `propagation-types`, `option-mir`, `array-hir` or
`array-hir-only` for compiler observations. The last mode checks the historical
rejection of array MIR and C. Use `result`, `options`, `propagation`, `must-use`,
`nested-tagged`, `struct-payloads`, `tagged-fields` or `tagged-arrays` for native
execution with the runner built from `tools/candidate/fairyc-candidate-c-native`.
