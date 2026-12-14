# Incremental native development in Fairy C 2.12

From [native_backend](../../examples/native_backend), run the build twice.

```sh
fairyc build --backend native --cache --jobs 4 --timings
fairyc build --backend native --cache --jobs 4 --timings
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
On a miss, eligible builds preprocess each C companion and generated CPU
helper with the selected compiler. A separate bounded object store uses
the source, flags, driver identity and version, environment, target,
preprocessed bytes and transitive header paths and contents. This can skip
compilation after a Fairy C edit. Preprocessing and linking still cost time.
Incomplete reports and volatile input bypass reuse. Optional include probes
in headers can prevent final recording even when preprocessing confirms a
companion hit. Use a clean build after changing implicit
system search rules or wrapper behavior outside the recorded dependencies.

IR reuse follows MIR verification. A function key covers resolved MIR,
target, CPU, local value types, direct callees' signatures, effects, return
origins and inline metadata. The key includes reachable layouts from
parameters, results, operations, nested fields, pointers and arrays.
Folded size and alignment results are part of the instructions. Unknown
types retain the full layout set. Positions and private local numbering
do not affect the key. Cached IR is an entire standalone definition. Separate object compilation limits cross-function inlining.
Use a whole-module build without `--cache` for production comparisons.

Editor checks can isolate same-span edits to private parameterless scalar
functions returning closed literal expressions in simple modules. Reuse
requires successful checking and matching type facts. Other edits use
module dependency checks or full analysis for changed declarations,
generic expansions and uncertain dependencies.

## Parallel compilation

Use `--jobs 1` for serial compilation or choose an upper bound from 1 to 16.
The default ceiling is four. Worker count respects GOMAXPROCS, unit count
and an estimated 512 MiB per compiler using available Linux memory, cgroup
v2 and Go memory limits when available. It always allows at least one job
on a miss. On failure, later work is canceled and earlier jobs finish to
select the first error in link order. All workers exit before cleanup.
Object ordering at link time is independent of completion order.

Omit `--cache` and `--jobs` to rebuild the complete LLVM module without
consulting these caches. No source migration or lock format change is needed.

## Reading the numbers

- Explicit `--jobs` with `--timings` selects the v2 report. `workers` is
  zero on a final hit. `cReused` counts reused C objects, including those
  already present in a final image. `irWorkNs` and `cWorkNs` sum job times,
  including lookup and preprocessing. Jobs overlap, so their sum can exceed
  the wall time `compileNs`. The original invocation retains v1.
- `inspect --cost` reports sorted `layoutDependencies` per function.
  A null list means the function has no record dependencies.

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
