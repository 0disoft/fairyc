# Candidate resource fixtures

Run from the repository root with the candidate images for the corresponding historical unit.
Use a separate output folder for each receipt.

```sh
go run ./examples/lexer_candidate/resourcecheck types --images /path/to/candidate --receipt .cache/types/receipt.json
go build -o .cache/native-runner ./tools/candidate/fairyc-candidate-c-native
go run ./examples/lexer_candidate/resourcecheck 22 --images /path/to/candidate --native-runner .cache/native-runner --receipt .cache/u22/receipt.json
```

The named suites are types, factories, moves, dead, branches, loops and cleanup.
Numeric suites under `cases/` check native lifetime traces. Unit 151 covers Result pairs.
Historical admission boundaries depend on the candidate revision, including deliberate rejection
of later features. Fixture source strings are Fairy C, with the module prefix added by the runner.
