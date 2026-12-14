# Fairy C 2.10 compiler contracts

## Scoped execution

The source rules in [scoped jobs](0019-parallel.md) still apply. Syntax
and AST nodes carry an optional position with a scope ID, begin and join
flags. Semantic analysis assigns a job kind and per-argument capture modes. HIR and MIR
use this descriptor on the original call or memory instruction. A one-job
scope has both flags. Scope IDs are local to a function and are not stable
identifiers across edits.

The verifier checks the descriptor against actual operand production,
callee types, control flow, ownership and the job budget. It rejects a
reused ID, an entry into the middle of a batch, a missing join, a mismatched
capture, an early result read or overlapping writes. The 2.13 verifier
follows continuation edges even when loop blocks are out of order. It
checks each array descriptor against the original borrow, field path
and fixed extent or a typed split parameter. Only programs using
jobs require the private `fairyc-mir-parallel/3` envelope. Rebuild old
parallel artifacts from source. Ordinary programs keep their wire version.

## Selecting a backend

```sh
fairyc capabilities --json --features
fairyc capabilities --target riscv64-linux-gnu
fairyc check --backend c --target riscv64-linux-gnu --report
```

The first two commands are static discovery. A partial feature supports
a subset of programs. The last command lowers the current application and
runs the selected backend's actual checks. It requires no installed linker.
Use `doctor` to check the machine. For example, the scoped jobs example
passes Linux C preflight and fails native LLVM preflight.

## Reviewing edits

```sh
fairyc check --json
fairyc fix --preview --all
```

The CLI and editor share candidate rules. The editor keeps its document
version, client diagnostics and token-preserving deletion checks. CLI
previews are insertion-only. The extended preview considers one punctuation
diagnostic or up to four independent shared-borrow and effect diagnostics
in one local file. It checks each semantic edit against the remaining
diagnostics and verifies the combined overlay through MIR. Ambiguous or
unverified batches yield no edits. An effect declaration changes the
caller's contract and requires human review. No command here writes fixes.
