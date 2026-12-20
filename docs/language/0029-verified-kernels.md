# Verified kernels and native tools

## 2.30 — Fixed vector contracts

`fairyc capabilities --matrix --operation simd.compress --backend native --target x86_64-linux-gnu`
returns fairyc.capabilities/v3. The fixedSIMD entries list accepted logical
shapes by backend. Empty lists mean unavailable. CPU-specific instructions
still require the corresponding positive runtime guard. Shape support
does not guarantee a particular instruction or an installed toolchain.

## 2.31 — Native array views

LLVM carries indexed borrows as a private pointer and usize length. Array
borrows, subranges, length, empty, indexed reads, element loans and writes
use the existing verified MIR. Subranges require start <= end <= length.
The failure edge still enters the existing cleanup and bounds trap path.
Byte literals use immutable storage. These descriptors are not C ABI types.

## 2.32 — Access summaries

Native lowering propagates scalar borrow read/write summaries across
direct internal calls with a bounded iteration budget. Unknown uses,
raw operations, foreign calls and escaping references stay conservative.
Consecutive successful checks of the same descriptor and index can
share one proof. Use `inspect --optimization-report --release` for
bounds, cost, register data and LLVM optimization remarks together.

## 2.33 — C interop

Native Linux AArch64 supports naturally laid out C records, including
homogeneous floating aggregates of up to four members, nested records
and indirect large records. Static-library ABI v1 retains its old limits.
On Linux, `fairyc bind demo.h [--output declarations.fy]` reads Clang's
AST for a trusted local LP64 header. It emits scalar prototypes, reports
unsupported signatures (including pointers) for manual review and never
overwrites an existing output. Review effects, names and ownership before use.

## 2.34 — Multiple resource dependencies

`@depends_on(a,b)` on a concrete factory requires both arguments to
be shared resource loans. Owners must already be bound and live. A child
cannot escape or be reassigned. While live or possibly live, it blocks
closing or editing either owner. Existing lexical cleanup releases the
child before the owners. A verified close ends the dependency. Factory
slot indices appear in the ownership report and FFI diff; the editor
and explain-ownership show the owner names together.

## 2.35
Use `layout Pair --soa 32` to generate columns for supported scalar fields.
On C11 aligned_alloc hosts, `use std.memory as memory` provides zeroed
`aligned(size, alignment)` with 16/32/64 byte alignment and automatic free.
Use len/read/write for checked byte access. Standalone kernel imports use
a reduced, separately digested SDK so LLVM need not compile unrelated IO.

## 2.36
For N = 16, 32 or 64, simd.read_u8xN(view, offset) zero-pads the tail,
and simd.write_u8xN(edit, offset, vector) writes only available bytes.
At or past length no bytes are accessed. simd.add_sat_bytes(edit, k)
uses the existing scalable Linux kernel with scalar fallback. No raw
address or vector-length-dependent type escapes these operations.

## 2.37
Native Linux @cpu(auto) dispatch uses the first scalar slice length
in bytes before considering the legacy first usize hint. For example
8 i32s meet the AVX2 size threshold. Use emit --ir to audit the
extent and probe order. Thresholds are static, not a speed guarantee.

## 2.38
On x86-64 Linux build with --release --pgo-generate, then run the
instrumented program with LLVM_PROFILE_FILE=train.profraw on representative
inputs. Use `profile merge train.profraw --output train.profdata` (new file)
and `profile inspect train.profdata`. Use matching clang, llvm-profdata
and ld.lld. Build with --backend native --cache --release --pgo-use
train.profdata --lto thin --timings. Final reuse distinguishes the profile
snapshot, generation mode and LTO mode. Training is always explicit.

## 2.39 — Kernel SDK (language 22, Linux)

Import the desired modules directly. Use an alias for std.simd so the
builtin simd namespace stays visible. These modules and std.memory can
be used without the full SDK. Refresh locks when changing SDK imports.
Importing unrelated SDK modules may still require the C backend.

```fairyc
use std.search as search
use std.numeric as numeric
use std.simd as lanes

main() -> i32 {
    assert(search.find(b"abc", 98) == 1)
    var pixels: [2]u8 = [1, 253]
    lanes.brighten(edit pixels, 4)
    assert(pixels[1] == 255)
    values: [2]i32 = [11, 31]
    return numeric.sum_i32(view values)
}
```

find returns the first offset or length. sum_i32 uses checked ordered
addition. chunk_len(remaining) clamps the runtime lane count. brighten
uses saturating addition. Run go run ./tools/benchmarks/native/runner search with
--position first, middle, last or absent. The default compares raw kernels
on 256 KiB. --safe compares std.search on 4096 bytes (the fixed array
limit), excluding preparation. Both include dispatch and timing overhead.
Compare only the same size and position; measurements do not establish
general parity with assembly.

## 2.40 — paired measurements and optimization decisions
Use inspect --optimization-report --json or --missed for function-level
decisions. Bounds proofs precede LLVM. LLVM pass remarks are separate.
go run ./tools/benchmarks/native/runner search --compare --size 4096 measures SDK, raw 32-byte and scalar-source
implementations on matching data. Allocation and copying precede timing.

## 2.41 — shared vector support policy
capabilities --matrix --lowering selects v4 with per-shape paths and
requirements. The v3 matrix and MIR preflight use the same policy. Portable
C and LLVM IR can still be scalarized. Check actual instructions with inspect.

## 2.42 — import-driven SDK selection and indexed kernel locks
Language 22 workspaces importing kernel modules resolve transitive SDK
imports. New kernel locks include sdkFiles (path to SHA-256); old pins
without this index retain legacy verification. Native executable generation
can drop unreachable SDK functions after MIR verification. Parallel jobs
and unverifiable projections keep the complete program.

## 2.43 — structured parent resource edges and declaration traces
explain ownership --json adds owners (symbol, name and declaration)
to dependent resource events. CLI and hover include owner lines. Symbol
identifiers are local to a compilation. The original parent label remains.

## 2.44 — aligned byte loans and growable buffers
std.memory.bytes / bytes_mut borrow an Aligned allocation. buffer()
returns a 64-byte aligned Buffer. reserve and resize return capacity and
length respectively. append adds a byte. clear retains capacity. contents
and contents_mut lend only initialized bytes. Growth allocates before
releasing old storage. Errors 1 and 2 mean overflow and allocation failure.
Direct mutable void pointer fields accept same-type local stores. SDK storage
operations still require exact embedded provenance. Refresh kernel locks.

## 2.45 — bottom-up borrow propagation and guarded view proofs
Direct scalar loan summaries propagate bottom-up through acyclic calls.
Cycles keep conservative attributes. Native indexing understands guarded
i < data.len on unique predecessor chains with unchanged operands. No
blanket noalias is inferred for borrowed descriptors or foreign calls.

## 2.46 — full-vector paths and bounded integer SIMD
simd.read and simd.write suffixes now include i32x4/8/16 and u32x4/8/16.
Offsets count elements. LLVM emits regular full-width accesses and masks
only the remainder. Release builds use the LLVM vectorizer after range
proofs, retaining checked arithmetic semantics. Floating slices are excluded.

## 2.47 — scan dispatch thresholds, profile training and cross LTO
Native inspect --optimization-report includes dispatchThresholds (bytes
for scalar slices, legacy usize units otherwise). Mask scans defer probes
until four vectors. GCC uses the same x86 clone inventory with GCC's own
resolver. Explicit --backend native --release --target aarch64-linux-gnu
or riscv64-linux-gnu accepts --lto thin/full. ld.lld combines Fairy IR
before the cross GCC link. C companions stay ordinary objects.
Run fairyc profile train --plan plan.json --output newdir in
a trusted x86-64 workspace with {"program":"app","runs":[["input"]]}.
It builds and executes the program repeatedly, records process timings,
and hashes the plan and merged profile. Use only repeatable workloads. Run `fairyc profile verify --plan plan.json --output newdir` to compare both plans.

## 2.48 — reviewable C declarations and explicit handle adapters
bind api.h --review returns Clang spellings and review-only suggestions.
Plain enum suggestions describe ordinals, not an ABI guarantee. Approve
filesystem adapters explicitly with --contracts handles.json. See
examples/sqlite_index/handles.json. The contract assumes zero success,
nullable void handles, int status and best-effort drop (release status
discarded). Failed out_owned acquisition cleans any returned handle.
out_owned_success assumes no ownership on failure. No pointer lifetime
is inferred from C. FFI diffs list direct MIR callers for changed imports.

## 2.49 — SDK and application workloads

- std.search.count counts an individual byte. either finds either of two
  bytes. pattern returns the first matching offset, zero for an empty
  pattern and the input length on a miss.
- std.memory.copy returns the shorter length. fill initializes a byte
  view. move_within(data, dst, src, size) checks both ranges and allows
  overlap. std.simd.darken saturates at zero. equal compares byte views.
- std.numeric.min_i32 / max_i32 return none on empty input. dot_i32
  returns error 1 for different lengths and preserves checked arithmetic.
- Native code supports the std.bytes read_u32_le and read_u32_be builtins
  on a view, including unaligned offsets and the original error offset.
- Kernel SDK imports now parse the reachable source graph. Native builds
  reverify before discarding unused SDK imports, records or drop glue.
  Updated embedded files require refreshing affected locks.
- The v4 capability path guarded-only means a guarded specialization may
  be present in MIR but cannot execute on this backend.
- Compare search implementations with go run ./tools/benchmarks/native/runner search
  --compare --size 262144 --position absent. The size must be a multiple
  of four in 16..262144. The SDK uses a dynamic aligned buffer above 4096.
  go run ./tools/benchmarks/native/runner run --metrics includes per-process peak RSS on Linux, executable bytes,
  throughput and actual warm builds including publication. Cache eligibility
  depends on toolchain and header inputs. No timing thresholds are implied.

## 2.50 — conditional-header revalidation and cache diagnostics
Native build --cache --explain-cache reports recordReason. A revalidated
image follows preprocessing and object and header identity checks. It is
distinct from an early hit. Time-dependent C inputs remain ineligible.

## 2.51 — embedded extension discovery and SDK dependency reports
inspect --dependencies [--json] [--locked] lists SDK modules, root imports,
incoming edges and runtime requirements. Add standalone modules under
namefirst/optional/std. Historical selection bits and unindexed pin lookup
remain confined to compatible layouts. Storage privileges are never automatic.

## 2.52 — verified MIR projection across native commands
Native check, executable build, IR emission and inspection share the MIR
SDK projection. inspect --full keeps all declarations, which may require
features unsupported on the chosen target. Raw --mir is unprojected.

## 2.53 — recursive borrow summaries and joined bounds proofs
Recursive scalar borrows use joint summaries. Bounds inspection accepts
guarded incoming copies only when all paths prove the access. Unresolved
calls and exhausted proof budgets retain conservative code generation.

## 2.54 — defined bit scans and SIMD mask reductions
bits.trailing_zeros, leading_zeros and count_ones operate on 64-bit usize.
Both scans return 64 for zero. Search find and count reduce packed masks.

## 2.55 — streaming compiled patterns and file match counts
std.matcher.compile(needle, ignore_ascii_case) copies a nonempty needle
and constructs its KMP table. Errors 1 and 2 mean invalid length and
allocation failure. feed counts overlapping matches across calls. reset
breaks continuity. The language22 SQLite example supports --count FILE
PATTERN (ASCII case-insensitive matching lines, no database writes).

## 2.56 — targeted C header review and owned pointer factories
bind api.h --review --target riscv64-linux-gnu uses the selected Clang
preprocessor (also aarch64 and x86_64 Linux GNU). A matching sysroot may
be needed. handles/v1 output owned plus consume supports void *make(void)
and void release(void *). Null returns error -1. Effects are filesystem.

## 2.57 — fallible release contracts and ownership graphs
Set close to a fresh function name on a status-based handles/v1 resource.
The edit wrapper returns ok(false) if already closed. consume invalidates
even on error. consume_success retains the handle for retry on failure.
Drop is still best effort. explain ownership FILE:LINE --graph [--json]
shows the union of observed dependency edges by declaration. Hover adds
indirect edges. This graph is not a path-sensitive execution trace.

## 2.58 — typed aligned buffers and bounded float vector access
std.memory.aligned_f32, aligned_f64, aligned_i32 and aligned_u32 take
nonzero element counts. view_T and edit_T borrow initialized elements
from distinct 64-byte aligned resources. SIMD reads zero-fill the tail
and writes truncate. Fixed float arrays remain transport-only.

## 2.59 — measured CPU dispatch floors and training provenance
Linux native build, inspect and emit --ir/--asm accept --dispatch-min N
(0..1073741824 bytes). This raises the existing @cpu(auto) probe floor
where the dispatcher has an extent. Hardware checks always remain active.
Both IR and final artifact cache keys include the selection.

The optional plan field dispatchMinBytes lists up to eight candidate floors.
`profile train` compares five process samples per candidate before PGO, retaining
the default unless a median improves by more than 3 percent. Treat this
as a local heuristic. Reuse the report buildOptions with a release native
build. Run the same training command with --verify to compare the plan,
compiler, CPU, workspace Fairy manifests and .fy/.c/.h/.S files, and profile
bytes. External dependencies, system headers, build/, training output and
environment variables are outside this check. It is not authentication.

## 2.60 — search diagnostics and optimization reason codes
go run ./tools/benchmarks/native/runner search --diagnose compares raw, scalar, auto, a forced baseline floor
and a local copy of the direct SDK kernel (which can inline). Use sizes
16..1048576 divisible by four. Compare aligned and tail sizes separately.
--baseline FILE checks compiler, model, affinity and workload before
reporting ratios. madNs is median absolute deviation. Optimization
decisions include a reasonCode and the enclosing function location.

## 2.61 — native execution planning and MIR projection diagnostics
Native emit, inspect and build resolve a plan using backend.Supports.
Optimization reports include projection status (full, no SDK, retained
declarations or verification fallback). check shares verified SDK projection.

## 2.62 — per-function dispatch floors and small buffer search
Use --dispatch-map '{"qualifiedName":4096}' for exact auto functions
identified by inspect. The global floor still applies. Small searches
below 8192 bytes avoid the auto dispatcher. Native Arm and RV probes
cache stable hardware bits atomically. Refresh locks importing search.

## 2.63 — joined array range proofs and leaf view alias scopes
Array bounds, checked increments and slice bounds share a bounded all-edge
walk of verified MIR. Calls, unknown writes and exhausted budgets keep checks.
Native safe leaf functions can mark an immutable exclusive view binding
disjoint from other parameter views. Shared views may alias each other.

## 2.64 — linear pattern search and ordered floating reductions
search.pattern uses constant-space two-way search from eight bytes.
Matcher remains the streaming KMP interface. numeric sum, dot, min and
max now have f32 and f64 suffixes. Terms are added in input order.
Extrema keep the first element on ties or unordered comparisons.
Typed buffers share zeroed allocation. Refresh affected SDK locks.

## 2.65 — early conditional image revalidation
Cached Linux AMD64 baseline builds without LTO or PGO can validate a
conditional image before lowering by replaying current preprocessing and
comparing every companion key. The preprocessor resolves absent/shadowed
headers. Unknown inputs fall back to normal compilation. Check recordReason
early_preprocessor_match and preprocessor_changed in build timings.

## 2.66 — normalized handles v2 and target record comparison
bind HEADER --review --target TRIPLE --compare-target OTHER compares
Clang declarations and available record layout bits. Missing layouts are
not evidence of ABI equivalence. handles/v2 requires an effects array
per resource. pointee accepts a canonical tag such as "struct db" for
opaque object pointers transported as *void. Owned factories reject null.
A success integer is allowed for out_owned with unconditional release.
Use descriptor for int(void) acquisitions (negative means failure) and
int(int) unconditional releases. Adapt variadic or stateful APIs in C.
The v1 status and pointer contracts remain available.

## 2.67 — branch-aware ownership evidence and release retry checks
Ownership graph JSON adds observed events, FFI paths and cleanup exits.
Branch labels identify nested then/else/case sites by source byte in
graph events and hover. Edge summaries remain unions at joins. Direct
zero tests of consume_success in drop distinguish failure (still owned)
from consumption. Borrowing a definitely consumed field is rejected.

## 2.68 — integrated training, verification and automatic PGO builds
On trusted Linux x86-64 projects with Clang and LLVM profdata,
run profile train --plan plan.json, profile verify, profile report, then
build --backend native --release --profile auto. The built-in Go
driver runs the workload. Move build/fairyc-profile aside to retrain.
The original plan is copied there. Example plan:
```json
{"program":"native-backend","runs":[[]],"exitCodes":[42],"dispatchMinBytes":[256]}
```
functionFloors maps exact auto names to candidate byte floors. The driver
scores each against total workload time, retaining gains above 3 percent.
dependencies lists additional inputs to hash. Checks include Clang, C
dependencies reported by -M and the profile snapshot. This is not a full
environment lock. Prefer manual --pgo-use for an externally managed profile.

## 2.69 — native project input checks and private scalar bindings
Linux LLVM now supports plain integer and bool records for internal calls.
Private C adapters can include fy_bootstrap.h with FY_PROJECT_PRIVATE_BINDINGS
for privateFunctions over i32, u32, i64 and usize (or void result).
These aliases are build-local. No private record ABI is exported.

For a Linux project with fairy.native-inputs.json, keep the digest from
inspect --native-inputs after review. Run build --backend native --locked
--input-digest HEX. The digest covers both manifests, declared companion
sources, headers and resources. Project headers are staged and compiler
dependencies are checked. This does not pin system libraries, tools or
link inputs and does not replace GCC --verify-native. To revert use the
existing C path with its own lock. No cache reuse of verified C objects.

go run ./tools/benchmarks/native/runner workloads compares C and native builds for
SQLite resource handling, zlib, numeric reductions and the original file
scanner with a small C reader. --full-file-cli requests the complete
filesystem CLI, currently outside the LLVM subset. The runner reports
unsupported builds and exits nonzero. Times include process startup.

## 2.70 — native compatibility reports and located blockers
inspect --compatibility [--locked] [--target ID] [--json] or inspect
--dependencies --runtime reports fairyc.compatibility/v1. Check compatible,
not the reporting command's exit code. Blockers use the first source byte
per function and reason. This is a lowering check, not a linker probe.

## 2.71 — Project reachable SDK types and declarations
Native projection follows types, foreign declarations, closures and drop glue. Failed MIR or transfer verification retains the original program.

## 2.72 — Lower borrowed strings, raw byte views and integer widening
The verified owner stays in MIR. Native code preserves pointer and length, normalizes null string data and admits only the HIR value-preserving integer conversions.

## 2.73 — Link projected Linux SDK components and nested private layouts
A verified SDK package identity admits only registered Linux symbols. Programs using process arguments receive a main wrapper. Private record layout recursion is bounded and stays outside the foreign ABI. Cast source types come from verified MIR OwnerType.

## 2.74 — Exercise full file search by default
The scanner skips runs without candidates while retaining cross-chunk partial matches. go run ./tools/benchmarks/native/runner workloads checks CLI arguments, directories, missing inputs and matches across 4096-byte reads. Use --scanner-only for historical C I/O.

## 2.75 — Validate parameterized C factories and native SQLite transactions
In handles/v2, parameters is an optional array of up to 16 i32 or u32 arguments matching C int or unsigned int. Arguments follow the parent and precede the output pointer. Run `CGO_ENABLED=1 go run ./_verify --kernels --backend native` from examples/sqlite_index for both profiles.

## 2.76 — Revalidate SDK companions before LLVM generation
Conditional build receipts replay the ordered SDK, CPU and project preprocessors. Timings include signatureNs and preprocessValidationNs on receipt lookup. Header hashing reuses one bounded buffer without skipping content checks.

## 2.77 — Explain ownership by lexical branch and track delayed release checks
Graph JSON adds branchEdges for selected branch events. Hover uses the lexical branch plus enclosing observations. Joined borrows after a possible consume are rejected. Immutable literal declarations may separate the release status from its zero test.

## 2.78 — Unify search kernels and evaluate held-out PGO runs
The SDK dispatches one private vector kernel with an 8192-byte default floor. A positive explicit tuning floor overrides it subject to architecture minima. Training plans can supply evaluationRuns and evaluationExitCodes. With those fields auto applies the tuned profile only for at least 5% median improvement on evaluation. The Go verifier checks C dependencies and legacy plans.

## 2.79 — Select backends explicitly and pin native tool identities
build --backend auto accepts Linux target, cache, locked and release options. Only typed backend capability blockers select C. Frontend, verification, generation and tool failures remain visible. Explicit native stays strict.
inspect --native-inputs --toolchain adds a tools-v1 digest for x86_64-linux-gnu, the compiler, clang and ld on PATH. Use it with --input-digest --locked --backend native without LTO. This is not a lock of system libraries or the sysroot.

## 2.80 — Share native planning and expose build --plan
Use build --plan [--json] to inspect automatic backend selection without emitting an artifact. The plan checks source and lowering capabilities, not host tools or actual cache hits. Check, inspect, plan and generation share the projection and native admission path. Explicit native never retries with C. Timings separate workspaceLoadNs.

## 2.81 — Validate installed header candidates for generated Linux companions
For default x86-64 Clang searches with SDK companions and no project C, receipts may record ordered search roots, installed headers and missing candidates for literal probes. Unrecognized probes and user C continue to use the real preprocessor. Timings identify header_evidence separately.

## 2.82 — Batch LLVM objects within source boundaries and fold zero arrays
Cached builds with at least twelve units group functions by source, size and block cost. The largest groups start first. SDK and project limits are twelve and four functions. Object identity hashes complete grouped IR. objectCompiles counts IR compiler jobs and compiled still counts functions. Constant zero byte arrays use one aggregate initializer.

## 2.83 — Use Linux target profiles and target-specific tool digests
Hosted LLVM selection and SDK admission use the requested Linux profile. Bare metal has no hosted SDK. inspect --native-inputs --toolchain --target ID produces tools-v2 for the compiler, transport driver, linker, ABI, driver search paths and driver-resolved named libraries. It does not hash the complete sysroot or transitive shared objects. tools-v1 remains available without --target.

## 2.84 — Lower C enum fields and packed and aligned private records
Native LP64 lowering uses C enum base widths and sign attributes. C records retain their existing calling convention classifier. Packed private records use alignment-one field accesses. Explicit alignment adds a trailing zero-length alignment member. Existing frontend restrictions on standalone foreign enums and packed C ABI remain in force.

## 2.85 — Track immutable release facts, retries and editor evidence
Conditional cleanup recognizes immutable status copies, comparisons, negation and tail conditions. A direct retry loop with a nonzero failure test may re-enter only with the original ownership state. Explicit breaks are joined separately. Hover shows the same bounded evidence events used by CLI review. Arbitrary calls and mutable aliases do not carry a proof.

## 2.86 — Generate named LP64 handle wrappers and borrowed buffers
handles/v3 requires named parameter objects. Scalars support i32/u32, i64/u64, usize/isize and f32/f64 with matching LP64 headers. A bytes parameter with ownership borrow expands to const unsigned char * and unsigned long. A borrowed cstring requires a NUL-terminated byte view without interior NUL. Pointers cannot be retained by the callee. See `go run ./examples/handle_factories/verify` for libpng and libcurl without network I/O. Earlier schemas retain their scalar rules.

## 2.87 — Share training identity and gate tuning on paired measurements
New training/v2 reports use Go profile inputs for both measurement and verification, including Clang dependencies. Legacy plans retain their original hash format. Seven alternating pairs must show at least six wins, median ratio <= 0.95 and ratio median absolute deviation <= 0.05. Evaluation runs are optional and heldOut records whether supplied. The first-hit dispatch policy recognizes verified mask and trailing-zero operations instead of SDK paths.

## 2.88 — Scan four safe vectors with verified constant-offset loads
std.search.find checks four vectors per 128-byte window and replays a matching window in order. Remaining vectors and scalar tails retain first-match semantics. Only a unique true predecessor proving the same view length can authorize complete constant-offset reads. Other reads retain the bounded partial-vector path.

## 2.95 — Per-ISA dispatch floors and verified loans

A dispatch map key can name one auto function or one variant of that function.
Use the exact qualified name from the optimization report. For example,

```sh
fairyc inspect --release --json --optimization-report --dispatch-map '{"$p1::main::search@avx2":256,"$p1::main::search@avx512f":4096}'
```

The available suffixes are `avx2` and `avx512f` on Linux x86-64, `sve` and
`sve2` on Linux AArch64, and `rvv` on Linux RV64. Variant keys require
a supported view or a usize extent. A floor is a positive byte count up to
2^30. Global and function floors remain lower bounds. A variant setting
can replace the first-hit scan default for just that ISA. Hardware minima,
mask-width limits, CPU checks and baseline fallback remain active. Inspect
reports effective bytes, while code generation rounds up to whole elements.

For x86-64 host training, add `variantFloors` to the existing plan. A search
application that accepts file names might use

```json
{
  "program": "search",
  "runs": [["train-a.txt"], ["train-b.txt"]],
  "evaluationRuns": [["eval-a.txt"], ["eval-b.txt"]],
  "variantFloors": {"$p1::main::search@avx2": [256, 4096, 16384]}
}
```

The trainer accepts up to 32 variant keys and eight candidates each.
Only host-supported ISAs can be trained. Evaluation arguments must be
disjoint from training arguments. Callers must also keep the underlying
datasets separate. Five-run medians select floors in sorted key order after
global and function tuning. Each winner stays active for later decisions.
The report includes `variantMediansNs`, selected `variantFloors` and
`evaluationGeomeanSpeedup` (baseline time divided by trained time, with
equal weight for each workload and pair). The paired acceptance rule from
2.87 still governs automatic application. Verification checks the CPU and
input identities and rejects selected variant values outside the saved plan.

LLVM can preserve an exclusive scalar loan through earlier direct reads in
the same block. An unexposed stack owner, one forwarding use and a verified
internal callee access summary are required for the call-site attributes.
A second argument carrying the same pointer prevents this proof.

### Search comparison

Run from the repository root with the new CLI on PATH.

```sh
go run ./tools/benchmarks/native/runner search --compare --size 262144 --samples 51
go run ./tools/benchmarks/native/runner cross-search --size 4100
```

The host report includes executable sizes and unavailable references.
Manual byte search uses AVX2 assembly or AVX-512BW intrinsics when supported.
The reference modes share an executable, so image size includes all compiled
modes. The cross check requires Clang, both Linux GNU cross GCC toolchains
with static libc, and QEMU user mode for AArch64 and RV64. It checks first,
middle, last and absent matches against the expected index in the scalar,
libc, SVE, SVE2, RVV and generated LLVM paths as applicable. It reports
checks and image sizes only. Measure throughput on native hardware.

## 2.101 — Explain automatic dispatch

```sh
fairyc inspect --json --explain-dispatch --function search --target x86_64-linux-gnu
```

For native Linux `@cpu(auto)` functions this adds `dispatchExplanation` alongside
the existing `dispatchThresholds`. It describes the generated policy. It does
not sample the host CPU or record which clone ran.

| Linux target | Probe order and minimum bytes |
| --- | --- |
| x86-64 | avx512f 1024, avx2 32 |
| AArch64 | sve2 128, sve 64 |
| RISC-V 64 | rvv 64 |

Each branch checks the size first, then calls its CPU probe. The first
supported eligible branch wins. If all fail, execution uses `base`.
`byteFloors` lists the hardware minimum, global `--dispatch-min`, function
and variant settings from `--dispatch-map`, scan default and mask minimum.
The scan default is 8192 only for recognized scans with no positive setting
for that branch. The mask minimum is four times the first mask vector's byte
width. The largest floor sets `minimumBytes`. `decidingFloors` includes ties.

`parameter` is the zero-based index of the first sized view, or the first
usize byte count when no sized view exists. The inclusive `minimumElements`
rounds up, so 2049 bytes require 513 i32 elements. With `extent` set to
`none`, parameter is -1 and probes run without a size check. The report
omits element counts and deciding floors in that case.

## 2.102 — Held-out workload checks and bounded dispatch search

Both controls are optional in a Linux x86-64 `profile train --plan` file.

```json
{
  "program": "search",
  "runs": [["train.bin"]],
  "evaluationRuns": [["short.bin"], ["long.bin"]],
  "dependencies": ["train.bin", "short.bin", "long.bin"],
  "strictEvaluation": true,
  "dispatchMinBytes": [256, 1024, 4096],
  "functionFloors": {"$p1::main::search": [512, 8192]},
  "reverseBuildLimit": 3
}
```

Either control requires evaluation argument lists disjoint from training.
List data files under `dependencies` so their contents enter the input hash.
Choose genuinely distinct data. Argument comparison cannot detect aliases.

Strict evaluation treats every evaluation run as required. It keeps the
seven alternating pairs and the aggregate gate (six wins, median trained
time divided by baseline time at most 0.95, ratio MAD at most 0.05).
A workload median ratio above 1.05 rejects the profile. Aggregate or
workload MAD above 0.05 takes precedence and defers the decision.
The training/v2 report's `strictEvaluation` contains the status, reason
and zero-based workload statistics. Only `apply` enables the profile.
Verification recomputes the decision from both saved timing matrices.

A reverse build limit of zero (default) keeps forward-only tuning. Values
1 through 8 enable deduplication by emitted element-count gates across
both passes. After global, function and ISA tuning, revisit those settings
once in reverse order, including removal of a floor. The limit counts
additional candidate builds. Each change must improve the training median
by more than 3%. Only the final PGO candidate sees evaluation inputs.

Compare separate reports with matching `comparisonSHA256`, which covers
CPU, tools, target, base build arguments, source hashes and the plan
excluding the reverse budget. Check `forwardDispatchOptions`, `buildOptions`,
`reverseBuilds`, `reverseMediansNs` (empty key for global, zero for removal),
`skippedEquivalentCandidates`, `dispatchInspectionNs`, `reverseElapsedNs`
and total pre-evaluation `trainingElapsedNs`. Enable the extra pass for
routine use only after repeated held-out gains over forward-only training.
