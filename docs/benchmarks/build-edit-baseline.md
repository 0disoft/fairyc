# Local build and edit baseline

Run from the compiler checkout on Windows AMD64 with MSVC and in WSL on the
Linux filesystem with GCC or Clang. Record the checkout commit, the compiler
identity (`fairyc --version`) and native tools (`fairyc doctor`). Run the
probes sequentially on an otherwise idle machine.

Run the existing footprint tool with an absolute path to the compiler and a
new output directory:

```text
go run -mod=readonly ./tools/dev/fairyc-bench run --output .cache/build-edit-footprint --fairyc <absolute-compiler> --languages fairy --profiles dev --workloads many-modules --modules 16 --repetitions 5 --edits 1
```

The runner writes `receipt.json` with cold, unchanged, and private-edit builds,
including process startup and publication. It compares each executable's
stdout with an independent reference and inventories retained files. The
five repetitions use new workspaces with empty build outputs and local
caches. OS and toolchain caches can be warm. The workspace uses ordinary
unlocked builds. Language 21 requires an explicit command to update a lock.

Set `FAIRYC_LOCAL_BASELINE=1` in the local shell and run:

```text
go test -p 1 -mod=readonly -count=1 -v ./internal/cli ./internal/languageserver -run "^TestLocal(WorkspaceBuild|EditDiagnostic)Baseline$"
```

- `TestLocalWorkspaceBuildBaseline` measures a two-package, locked,
  development build inside the test process. It separates preparation
  (workspace load, lock verification, frontend and C emission), native
  compilation and linking, and executable publication. It checks the exit code
  of each compiled program. Lock creation and refresh, process startup, and
  program execution are outside the timers. Retained MIR cache bytes are
  measured separately, after a successful `check --locked --cache`.
  Set `FAIRYC_LOCAL_BUILD_CACHE=1` in addition to `FAIRYC_LOCAL_BASELINE=1`
  to run the same build phases with the v0.11.0 MIR cache policy. Leave it
  unset to measure the default. The `mir_cache` field identifies the policy.
- `TestLocalEditDiagnosticBaseline` keeps one or two independent projects
  open and changes the same source file 40 times per configuration. Samples
  time the server's entire change handler through diagnostic publication,
  including message encoding. The edited document must receive empty
  diagnostics at the requested version. The test reports the nearest-rank p95
  and the raw samples. Editor and stdio transport time are outside the timer.

Keep the footprint receipt and both test report logs together for each host.
Compare matched workloads on the same host and toolchain. The measurements
have no timing pass threshold and are outside the hosted CI measurements.

## Native object reuse comparison

For language 21 use Linux AMD64 GCC with compilers supporting explicit
native locks. The baseline is optional. Historical commands below for older
language revisions require the matching checkout and fixtures.

```text
python tools/measure-native-rebuild.py --baseline <before> --candidate <after>
```

The script measures release builds of the locked file-search example and a
fixed arithmetic program with 12 modules and 216 helpers. Each compiler starts
from an isolated cache. For each sample it builds cold, rebuilds the unchanged
sources, edits a function body, then changes a public signature and updates
its caller. The cold and both edit stages run `lock --native` with the matching profile.
The unchanged stage reuses the lock. `seconds` times only the build,
`lock_seconds` records lock time and `total_seconds` sums the two. Cold
builds follow lock preparation, which may already warm toolchain caches.
Use `--cache` for persistent MIR. Execution, file inventory and compression
are outside these timers. Cache bytes count regular file contents in the
isolated cache and local MIR tree. The ZIP contains just the executable
(DEFLATE level 6). This is a size proxy, not a release archive. File Search
also checks three separate 1 MiB scans per stage and records median throughput
including process startup. For check-only comparisons use
`python3 tools/measure-locked-check.py --fairyc /path/to/fairyc --small`.
Its initial and edit lock samples are separate from plain and cached checks. Each executable
must return the expected status and stdout. The JSON contains command
medians, raw samples and the candidate's `build --timings` records.

For the application-size control, export Brownie C commit `5ed5d651` into a
scratch directory with `fairy.toml`, `fairy.lock`, both native configuration
files, `src` and `native`. Use a Linux filesystem for the WSL copy. The probe
changes the release report's version provider and checks returned metadata.
Pass `--baseline` to compare both compilers and check identical stdout.

```text
python tools/measure-native-rebuild.py --candidate <after> --brownie-snapshot <scratch-export> --samples 1
```

### v0.53.0 Linux partition growth

Use two compilers that support `build --timings`. This variant runs the
12-module arithmetic workload and adds 24 arithmetic operations to the
first edited helper. Each compiler gets its own empty cache per sample.

```sh
python3 tools/measure-native-rebuild.py --partition-growth --baseline <v0.52.0> --candidate <v0.53.0> --samples 3
```

On Ubuntu AMD64 with GCC 15.2.0, three alternating pairs produced the
following results. The counts cover generated objects only. The runtime
compiled separately and the executable was linked on every build.

| Edit | Generated compiles, before → after | Median seconds, before → after |
| --- | ---: | ---: |
| Cold | 3 → 3 | 2.11 → 1.68 |
| Unchanged | 0 → 0 | 0.62 → 0.36 |
| Body growth | 2 → 1 | 2.67 → 1.56 |
| Public signature | 3 → 3 | 2.66 → 1.64 |

All 24 programs returned the expected status and stdout. The counts were
consistent across samples. Body-edit times ranged from 1.79 to 3.84 seconds
before and 1.35 to 1.85 seconds after. Timing varies with host load and
partition size. Compare cache counts as well as elapsed time.

### v0.43.0 local results

The baseline was `5dcd1741`. The table gives command medians in seconds
from three paired samples on Windows/MSVC and WSL/GCC 15.2. All 96 executables
matched the expected status and stdout. Other local builds were active during
the measurement.

| Host and workload | Cold, before → after | Unchanged, before → after | Body edit, before → after | Public API edit, before → after |
| --- | ---: | ---: | ---: | ---: |
| Windows file search | 5.24 → 4.42 | 6.77 → 3.05 | 4.95 → 6.73 | 4.62 → 4.03 |
| Windows arithmetic modules | 5.89 → 7.93 | 1.94 → 3.62 | 3.41 → 6.59 | 4.10 → 6.83 |
| WSL file search | 2.26 → 2.74 | 0.82 → 0.63 | 0.79 → 0.87 | 0.88 → 1.43 |
| WSL arithmetic modules | 8.70 → 7.26 | 1.73 → 2.04 | 11.91 → 6.71 | 12.25 → 7.10 |

The WSL file-search run recorded two object hits and a fresh link for the
unchanged build. Both edits missed the whole-unit cache. The WSL arithmetic
workload already used partition caching on the baseline. The candidate hit
three partitions on an unchanged build, two after the body edit and zero after
the public edit. Windows kept its existing object-cache policy. The Windows
and large WSL time variations include other host work.

The Brownie C export ran once per host with the candidate and explicit
600-second compile and 120-second link limits. The release-report output
matched the expected version in each case, and the cold and unchanged
executables printed identical reports on their respective hosts.

| Host | Cold | Unchanged | Body edit | Public API edit |
| --- | ---: | ---: | ---: | ---: |
| Windows/MSVC | 256.60 s | 75.16 s | 324.35 s | 237.51 s |
| WSL/GCC | 110.93 s | 27.12 s | 99.89 s | 94.83 s |

The unchanged build used the existing partition cache for all 99 eligible
Windows objects and all 26 WSL objects. Changing the version provider's body
or its public signature missed all of those keys in this workload.

## Initial v0.10.0 observations

The local probes ran with Go 1.27.4, MSVC 14.52 and Windows SDK 10.0.26100.0
on Windows, and GCC 15.2 with glibc 2.43 on WSL Ubuntu 26.04.1. Each host
validated 15 native executables and 80 versioned diagnostic publications.

| Host | Unchanged build preparation, median | Unchanged build C compile/link, median | Populated MIR check cache | Diagnostics p95, one / two roots |
| --- | ---: | ---: | ---: | ---: |
| Windows/MSVC | 180 ms | 5.21 s | 10,624 bytes | 2,847 / 2,207 ms |
| WSL/GCC | 9.40 ms | 4.86 s | 10,624 bytes | 11.98 / 9.90 ms |

Other local builds were active during these observations. The Windows
diagnostic samples varied by orders of magnitude. Rerun on an idle host
before using latency ratios to evaluate an optimization.

## v0.11.0 comparison

The editor probe alternated the v0.10.0 server and the changed server three
times on each host. The table reports the median of three p95 values, with
40 edits in each run. The one-root control also varied, so these timings
describe the local runs rather than an isolated production effect.

| Host | One root, before → after | Two roots, before → after |
| --- | ---: | ---: |
| Windows/MSVC | 21.44 → 13.91 ms | 25.87 → 19.65 ms |
| WSL/GCC | 8.27 → 5.80 ms | 9.55 → 5.37 ms |

The build probe uses the same two-package executable and runs five
independent sequences per cache setting. Its warm, unchanged-build
preparation time includes reading the lock, analyzing current input, and
emitting C. With the cache enabled it also includes hashing the test
executable and validating the cache. The cache tests separately verify that
a warm cache reuses MIR without lowering.

| Host | Warm preparation, default → cached | Warm C compile/link, default → cached |
| --- | ---: | ---: |
| Windows/MSVC | 8.72 → 159.01 ms | 650.78 → 1,318.46 ms |
| WSL/GCC | 9.95 → 79.18 ms | 1,018.97 → 362.30 ms |

Cache validation cost more than fresh lowering for this small workspace.
Native phase times also varied between runs. Use a representative workload
before deciding whether persistent reuse saves build time.

## v0.17.0 Windows generated partitions

The Windows/MSVC probe builds a locked `fairyc-language/20` application in
release mode. Its eight arithmetic modules each call 16 helpers, and a C
bridge calls a generated private binding. Each timed sample covers the entire
build command, including the final link. The probe compares CLI output and
runs every image outside the timed interval to check its exit code against
an independent calculation.

```text
python tools/measure-windows-partitions.py --baseline <before.exe> --candidate <after.exe>
```

Across five alternating warm pairs on the same host, the median went from
14.01 s to 4.83 s, a 65.5% reduction against the 20% admission threshold.
The first build with no cached generated partitions took 12.84 s with the
baseline and 41.87 s with the candidate. A separate three-pair rerun while
other local tests were active measured 24.72 s to 10.85 s warm (56.1%)
and 41.50 s to 52.27 s on the first build. The first candidate build includes
preprocessing and populating the cache. These results describe this workload
on one host.

The cache applies to large generated partitions in Windows MSVC optimized
applications with private Fairy bindings. The shared header, preprocessed
input and toolchain identity enter the cache key. The build still compiles
bridge sources and resources as needed, links the image, and validates it.

## v0.22.0 editor semantic input reuse

The editor builds its source and import indexes from the same reachable
package instances used for the contextual compiler check. Each changed
snapshot prepares the compiler input once. SDK authority checks and
cancellation still run on the current snapshot.

The existing edit-to-diagnostic probe ran in seven alternating pairs against
`68cc0473` with Go 1.27.4. Each p95 covers 40 edits. The table reports the
median of the seven p95 values in each configuration.

| Host | One root, baseline → candidate | Two roots, baseline → candidate |
| --- | ---: | ---: |
| Windows | 17.61 → 14.65 ms | 15.25 → 14.09 ms |
| WSL2 | 2.66 → 2.91 ms | 2.63 → 2.49 ms |

The timings varied between runs, with other local validation active during
the Windows probe. The WSL2 single-root median increased in this sample.

Starting with [1.4](../adr/0580-locked-native-object-reuse.md), the native
lock step may populate the local object cache. A cold sample begins before
locking. Its build-only timer can include object hits. Use the median of
paired totals when comparing the edit cycle across versions.

## Locked development builds of File Search

Run both compilers on the same host. Use versions that support `--timings`.

```sh
python3 -B tools/measure-native-rebuild.py --development-file-search \
  --baseline /path/to/previous/fairyc --candidate /path/to/new/fairyc --samples 5
```

The script alternates compiler order and verifies the examples after each
build. Compare cold, unchanged, body edit and public API edit medians.
For eligible candidates inspect the unchanged rows for `build.artifact`
equal to `hit` and empty tool steps. Record the separate 1 MiB generated
workload using `fairyc-bench` for the unlocked case. Keep packaging size
and runtime throughput separate from build wall time.

## Development builds across modules

```sh
python3 -B tools/measure-native-rebuild.py --development-multi-module \
  --baseline /path/to/previous/fairyc --candidate /path/to/new/fairyc --samples 3
```

This locked development comparison runs 12 provider modules and an entry
module. Each sample starts with isolated caches, verifies the executable
after each build and alternates compiler order. Compare wall-clock medians
and the individual `steps.compile.calls` counts. Check both `partition`
and `partition_snapshot` depending on GCC eligibility. A final hit has
empty tool steps. Keep cold, unchanged, private edit and public API edit
observations separate.
