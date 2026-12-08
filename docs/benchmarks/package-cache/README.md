# Package cache measurements (Phase 3)

Measured 2026-10-21 at clean commit `b2181e660a78555bc2066ae640d3e80d362d29ab`, Windows 11 Pro build
26300, amd64, Ryzen 5 7430U (6c/12t), 33,654,575,104 bytes RAM, go1.27.1, CGO disabled;
observed clock resolution 518,100 ns.

Verified-MIR package cache measurements on the two-package synthetic `workspace_quickstart` workspace
(65 samples). They do not measure native C object or executable build times, runtime or compiler
throughput, or large-project scaling. Fixture preparation, edit-suite warmup, and the standalone
compiler build are outside the recorded durations; no speedup is claimed at this workload size.

| Suite | Condition | Median | Hits | Misses | Samples |
| --- | --- | ---: | ---: | ---: | ---: |
| In-process | cold fallback | 4.8272 ms | 0 | 2 | 1 |
| In-process | warm all-hit | Below resolution | 2 | 0 | 1 |
| In-process edit | no-op | 1.6179 ms | 2 | 0 | 9 |
| In-process edit | private root | 1.6190 ms | 1 | 1 | 9 |
| In-process edit | private dependency | 1.0978 ms | 1 | 1 | 9 |
| In-process edit | public dependency | 1.2779 ms | 0 | 2 | 9 |
| Persistent | cold fallback | 164.2981 ms | 0 | 2 | 9 |
| Persistent | warm all-hit | 143.4814 ms | 2 | 0 | 9 |

Medians for n=9; single-observation rows show the measured duration. Hits and misses are per sample.
The warm in-process sample reported 0 ns and was marked below clock resolution; treat it as censored.
Persistent rows retained 2 entries and 13,152 bytes throughout.

Retention (entries/bytes): 2/13,152, 3/17,530, 4/21,908, 5/30,722, then 6/41,504 for steps 5–9; evictions 0, 0, 0, 0, 1, 0, 1, 0, 0 (total 2); record rejections 0.

In-process samples execute the interpreter (42 each). Persistent rows time the caller process through
exit, including workspace and cache I/O; they require verified MIR via the cache CLI and do not execute
the interpreter. A 1-hit/1-miss row means one hit and one miss; fallback may lower the full program.

Retained bytes are logical cache record bytes; physical disk, temp files, and compiler outputs are not
measured. [Phase 3 is satisfied for current Stage 0 scope; inline admission requires reopening](../../product/01-roadmap.md#phase-3-modules-package-builds-and-bounded-caching).

Raw: [process.json](process.json) · [edits.json](edits.json) · [persistent.json](persistent.json) · [growth.json](growth.json) · [environment.json](environment.json)

Reproduce from the repository root in PowerShell:

```powershell
$env:CGO_ENABLED = "0"
go run -mod=readonly ./tools/dev/fairyc-windows-host-smoke --cache-measurements-only
```

## Opt-in locked check in v0.5.0

This comparison measures fresh CLI processes from start through exit. The
workspace has one root and eight member packages, each with one source file,
64 private functions and one public function. The root calls each public
function, for 521 MIR functions in all. Go 1.27.1 built the compiler for
each host with CGO disabled. After generating the lock and warming both
commands, the benchmark alternated the order of 11 pairs and compared
exit status, stderr and stdout.

| Host | `check --locked` median | `check --locked --cache` median |
| --- | ---: | ---: |
| Windows AMD64 | 504 ms | 1,953 ms |
| Ubuntu WSL2 AMD64 | 219 ms | 2,165 ms |

This workload missed the target of a 20% median reduction. The cache can
skip MIR lowering on a complete hit, but still runs source analysis,
decodes and re-encodes persistent records for validation, and verifies the
reassembled MIR. The stable command keeps persistence opt-in.

## Paired locked checks in v0.8.0

The 521-function fixture was run on Windows AMD64 and Ubuntu WSL2 AMD64
using Go 1.27.1 builds with CGO disabled. The runner interleaved the v0.7.0
and v0.8.0 processes for 11 samples per case, checked exact JSON output parity,
and refreshed locks outside the timed edit samples. Private edits change a
member's function body. Public edits add a member export.

| Host | Input | v0.7.0 cached | v0.8.0 cached | v0.8.0 plain |
| --- | --- | ---: | ---: | ---: |
| Windows | Unchanged | 204.07 ms | 179.45 ms | 102.50 ms |
| Windows | Private edit | 423.02 ms | 399.05 ms | 101.93 ms |
| Windows | Public edit | 367.98 ms | 356.46 ms | 94.25 ms |
| WSL2 | Unchanged | 123.03 ms | 99.94 ms | 22.97 ms |
| WSL2 | Private edit | 346.32 ms | 301.21 ms | 21.53 ms |
| WSL2 | Public edit | 341.86 ms | 311.37 ms | 20.19 ms |

The unchanged cache path was 12% faster on Windows and 19% faster in WSL2
relative to the old cache path. It missed the target of 20% below plain
`check --locked` on both hosts. A WSL2 CPU profile of the baseline showed time
in the executable digest, SDK setup, artifact decoding, canonical encoding,
and MIR reassembly. The revised path fingerprints embedded SDK bytes without
parsing them for the fallback cache identity, shares prepared ordinary
package input, and avoids validating individually sealed MIR artifacts twice.
The executable digest, canonical record checks, and final program verification
still run. Persistent reuse remains opt-in.

To reproduce, pass the local executables built from the two revisions:

```text
python -B tools/measure-locked-check.py --fairyc <candidate> --baseline <v0.7.0-compiler> --json
```

## Shared semantic input in v0.17.0

The stable check now uses one semantic package input for its file count and
compiler analysis. The same input enters the opt-in persistent cache and any
ordinary fallback, including generic workspaces.

The process comparison below paired the change with `7f608e91` on Windows
AMD64 and Ubuntu WSL2 AMD64. Each case used seven interleaved samples and
required identical JSON. The small fixture has one dependency with four
private functions. The larger fixture has eight dependencies and 521 MIR
functions. Times are process medians in milliseconds, before → after.

| Host / fixture | Input | Locked | Locked with cache |
| --- | --- | ---: | ---: |
| Windows / small | Unchanged | 127.55 → 150.39 | 205.01 → 238.26 |
| Windows / small | Private edit | 93.52 → 101.44 | 196.52 → 214.81 |
| Windows / small | Public edit | 92.10 → 96.56 | 263.86 → 216.61 |
| Windows / larger | Unchanged | 134.54 → 149.46 | 243.05 → 258.17 |
| Windows / larger | Private edit | 138.96 → 118.03 | 406.62 → 414.12 |
| Windows / larger | Public edit | 236.67 → 189.29 | 725.37 → 693.32 |
| WSL2 / small | Unchanged | 10.74 → 10.69 | 76.22 → 76.02 |
| WSL2 / small | Private edit | 9.59 → 11.93 | 105.74 → 105.99 |
| WSL2 / small | Public edit | 10.00 → 10.52 | 107.99 → 114.32 |
| WSL2 / larger | Unchanged | 38.84 → 39.21 | 215.47 → 219.35 |
| WSL2 / larger | Private edit | 30.25 → 32.36 | 294.22 → 324.30 |
| WSL2 / larger | Public edit | 27.47 → 28.55 | 330.36 → 307.88 |

The mixed wall-clock results do not establish a general speedup. Other local
workloads ran during the paired measurements. A separate WSL2 CPU profile of
80 warm, cached checks of the larger fixture sampled 20.16 seconds. The
inclusive totals were 6.57 seconds in key generation, 7.89 seconds in
persistent lookup and decoding, and 0.91 seconds in reassembly. MIR
verification accounted for 0.14 seconds within reassembly. Persistent
workspace caching remains opt-in.

For a paired comparison, run the previous reproduction command with the two
local binaries, using `--small` for the smaller fixture and omitting it for
the larger one.

## Bounded package restoration in v0.22.0

The ordinary and generic key encoders append canonical fields into caller-local
storage. Generic keys append the base tuple directly and fill its original
length field in place. The exact digest of the running executable still enters
every persistent key. Each request can verify up to four independent disk
records concurrently, capped by available Go parallelism. Reassembly consumes
those results in package order and still verifies the resulting MIR. Unusable
or incomplete records still take the existing fallback path.

Paired fresh compiler processes built with Go 1.27.4, CGO disabled, compared
the candidate with `68cc0473`. The warm columns use 11 pairs from
`tools/measure-locked-check.py --json`. The first cached check uses nine
alternating pairs, with a fresh fixture and a generated lock for every run.
Every pair compares the complete JSON report.

| Host / fixture | Warm unchanged, baseline → candidate | First cached check, baseline → candidate |
| --- | ---: | ---: |
| Windows / 521 functions | 240.50 → 181.15 ms | 789.24 → 734.86 ms |
| Windows / small | 137.32 → 143.47 ms | 259.52 → 220.66 ms |
| WSL2 / 521 functions | 177.12 → 137.15 ms | 427.23 → 387.09 ms |
| WSL2 / small | 66.95 → 65.77 ms | 117.51 → 110.49 ms |

The large warm case improved 24.7% on Windows and 22.6% on WSL2. The small
Windows warm case took 4.5% longer while other local validation ran. Edit
samples had mixed results. The large fixture's plain locked-check medians
were 109.72 ms on Windows and 39.27 ms on WSL2 with the candidate.
