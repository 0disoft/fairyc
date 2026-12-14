# Incremental native development in Fairy C 2.7

From [native_backend](../../examples/native_backend), run the build twice.

```sh
fairyc build --backend native --cache --timings
fairyc build --backend native --cache --timings
fairyc inspect --cost --bounds --vectorization --release
```

## Reuse boundaries

Linux AMD64 and RV64 baseline builds with `--cache` validate the workspace
and requested source lock before lookup. The private, bounded package
store keeps final images separately from LLVM function IR and objects.
A hit republishes the image even when the old output is missing. No external
compiler or linker runs. The cache assumes trusted local tools and inputs.
Neither host-tuned builds nor freestanding objects use this cache.

The final key covers package and manifest digests, workspace path, lock,
target, release mode, compiler executable digest, tool paths, environment
and companion C configuration and contents. The driver verifies native
dependency signatures including header contents and file identities for
tools and link inputs. Recording requires GNU linker dependency reports.
Inputs such as time macros or optional includes can prevent recording.
A final miss can still reuse verified package work and compiled functions.
Each link rebuilds C companions. Use a clean build after changing implicit
system search rules or wrapper behavior outside the recorded dependencies.

IR reuse follows MIR verification. A function key covers resolved MIR,
layout definitions, target, direct callees' signatures, effects, return
origins and inline metadata. Layout changes conservatively invalidate all
IR units. Separate object compilation limits cross-function inlining.
Use a whole-module build without `--cache` for production comparisons.

Editor checks can isolate same-span edits to private parameterless scalar
functions returning closed literal expressions in simple modules. Reuse
requires successful checking and matching type facts. Other edits use
module dependency checks or full analysis for changed declarations,
generic expansions and uncertain dependencies.

## Reading the numbers

- `finalCache` describes the lookup. `hit` bypasses frontend and code generation.
  `no_record` means no matching entry. `native_changed` rejects stale evidence.
  `finalRecorded` reports a new store write. A hit needs no new write.
- `compiled` and `reused` count Fairy functions. A final hit counts all as
  reused. `irReused` counts individual IR loads on misses. `cCompiled` counts
  C companion compilations. `links` counts final links.
- Times are nanoseconds. Loading includes lookup. Compilation includes object
  cache work. Total time includes additional driver work such as recording
  evidence and can exceed the sum of the named stages.
- `--cost` reports direct MIR sites, including external calls, known C allocator
  calls and cleanup paths with actions. Unknown external allocation behavior
  produces null. Stack usage and inline remarks come from Clang.
- `--bounds` counts MIR array guards and separately counts identifiable bounds
  trap calls in optimized LLVM IR. A merged dynamic exit status or an
  unclassified freestanding trap yields null. Inlining and merged exits mean
  the difference cannot be interpreted as the number of checks removed.
- `--vectorization` separates positive loop and SLP optimization remarks from
  assembly register heuristics. Vector register moves alone do not prove
  successful vectorization.
