# Candidate SDK and native execution checks

From the repository root, select a JSON file stem from `cases/` or `program_capacity`.
Supply the original candidate image(s) and the native runner.

```sh
go build -o .cache/native-runner ./tools/candidate/fairyc-candidate-c-native
go run ./examples/lexer_candidate/sdkcheck sdk_vector --images /path/to/candidate --native-runner .cache/native-runner --receipt .cache/vector.json
```

The Go runner writes Fairy C source files and manifests, checks compiler diagnostics,
and compares both native profiles with the recorded expectations. File suites use the
Windows runtime. The file_tokens suite also requires the reference loader under
`.cache/candidate-fs/candidate-loader-dev.exe`. Use separate runs for each suite.

Run the emitted scanner corpus with `go run ./examples/lexer_candidate/sdkcheck scanner_corpus --images IMAGE... --receipt FILE`. This uses the Windows native Go test and requires both compiler profiles.
