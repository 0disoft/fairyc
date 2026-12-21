# Language 23 and public C boundaries

Fairy C 3.0 development builds create language 23 console projects by
default. The [language 22 productions](../../spec/grammar/language-22.ebnf)
still apply. Language 23 adds a checked use of the existing attribute syntax
and tightens ownership admission. Explicit language 22 workspaces keep their
previous semantics. Use `fairyc new demo --uid example.demo --template v2`
when targeting the previous compiler.

## Handle acquisition

```fy
@ffi_release(dispose)
@ffi_owned(Result)
extern C acquire() -> *void

@ffi_consume(p)
extern C dispose(p: *void)

export use_handle() {
    p := unsafe { acquire() }
    unsafe { dispose(p) }
}
```

The local foreign name in `@ffi_release` selects the consumer for all owned
outputs of that declaration. Its C link name enters the evidence. It must
take one consuming argument matching the handle type. Split an API with
different release functions into separate adapters. Use an adapter when
null is a failure and the consumer cannot accept null.

A public safe function cannot reach an unchecked declaration, unbounded
retention, a borrowed C result without a proven origin, or an acquisition
without a release function through the resolved call graph. Use a resource
wrapper for raw results or expose an explicitly unsafe API. Private helpers
are included in the check. Consuming a raw parameter without an established
transfer is also rejected on a safe public path. Resource cleanup must
discharge tracked obligations on continuing exits. Traps do not unwind.

The zero status of an i32 success-only call transfers ownership. On failure
a consumed input stays owned and an out-owned slot must remain empty.
Unconditional out-owned applies even on failure. A conditional close with
no proven failure handling cannot serve as complete cleanup. The compiler
does not guess whether retrying a C operation is legal.

## Review and identity

```sh
fairyc ownership-diff --contracts .
fairyc ownership-diff --contracts ../old ../new
```

The one-workspace form emits [ownership-review/v2](../../spec/cli/ownership-review-v2.schema.json).
The two-workspace form requires the same root UID, emits
[ownership-diff/v3](../../spec/cli/ownership-diff-v3.schema.json) and returns
1 on changes. A changed SDK digest conservatively marks every local package.
The command compares identities. It does not decide caller substitutability.
The existing review and diff commands retain their wire formats.

The language 23 descriptor changes the domain version byte to 7 and writes
a length-prefixed canonical boundary record after each module path.
Declarations are sorted by name. Slot indices start at zero and put the
return value last. Conditions, release links, target, raw signatures,
borrow origins and dependent result parents enter the descriptor. Private
C declarations count, so changing an internal adapter can invalidate a
package. Public IDs use `fyif7-sha256-`. The cache continues to store the
digest in its existing container. A v6-only descriptor cannot supply a v7
review. The release-bearing MIR wire version is `fairyc-mir-ownership/1`.
Decoding checks the release target and rejects incompatible handle types.

These are source-level checks. The report separates C declaration premises
from trusted SDK 2.2.0 runtime assumptions. In particular malloc and
aligned_alloc are paired with free in the SDK report. The compiler does
not verify the allocator implementation, arbitrary pointer casts or
external code. Continue checking actual headers with `ffi-check` and use
the native lock workflow for the selected toolchain.

## Moving a language 22 workspace

Keep the previous compiler and a clean revision of all inputs. Run in the
workspace root with local packages using the standard src directory.

```sh
fairyc migrate --from 2 --to 3 --check
fairyc migrate --from 2 --to 3 --check --json
fairyc migrate --from 2 --to 3 --write
fairyc prepare --all
fairyc check --locked
fairyc test --locked
```

The dry run returns the formatting-difference exit code for pending edits.
The staged copy must pass compilation and migration contract comparison.
No annotations are inferred. If new annotations are needed, switch all
local manifests together in a separate working copy, review each boundary
and regenerate the lock there. Mixed-language local graphs are rejected.
The lock schema remains v2. Successful automatic migration keeps originals
in `.fairyc-v2-backup`. To roll back, restore the original manifests and
lock together, remove a newly generated lock if none existed, then rebuild
using the previous compiler. Preserve intervening edits before restoration.

## Result-specific parents in 3.2

A language 23 factory can declare which shared resource arguments must
outlive the payload of each result tag. For example, a failed operation
can return a recovery handle that still needs the second database.

```fy
@depends_on_path(ok, a)
@depends_on_path(err, b)
export choose(a: view DB, b: view DB, flag: bool) -> result[Child, Child] {
    if (flag) { return .ok(Child { n: a.n }) }
    return .err(Child { n: b.n })
}
```

The declaration is a promise by the factory. Each path starts at the
return type and follows one `ok` or `err` per result until it reaches a
resource. The remaining arguments are distinct shared resource parameters.
For example, `@depends_on_path(err, ok, a, b)` protects both parents on
`result.err.ok`. An omitted path declares no parent dependency. Use one
annotation per path on a concrete free function. Do not mix this form with
`@depends_on`. The existing success-only annotation still works with `try`.

Bind the result locally and switch on the moved binding, or switch directly
on the call. For the example above, given local owners a and b, a by-value
close function and a shared read function, the caller can do the following.

```fy
c := choose(view a, view b, flag)
switch (move c) {
    case .ok(x): {
        close(move b)
        return read(view x)
    }
    case .err(y): {
        close(move a)
        return read(view y)
    }
}
```

Until a switch consumes the result, all possible parents stay protected,
including across joins and loops. A nested switch narrows the remaining
paths again. Passing the same owner twice preserves that owner on either
arm. Moving or modifying a protected parent produces E1110. The ordinary
rules for joining moved owners still apply. A dependent payload cannot
escape its cleanup scope. Handle both arms explicitly instead of propagating
a path-specific failure with `try`.

The v7 interface records one relation per declared path with zero-based
parameter slots. Update readers of the ownership review schema to accept
nested result paths before publishing these annotations. To revert, restore
the previous factory and caller together, keep both parents alive until
cleanup and rebuild dependents.

## Caller-specific dependency checks in 3.3

Use the Go CLI to record a checked language 23 application with its
current dependencies. The candidate provider can prepare its own snapshot
separately, using the same package UID, features and target.

```sh
fairyc ownership-diff --callers ./app > baseline.json
fairyc ownership-diff --callers ./candidate-library > provider.json
fairyc ownership-diff --callers baseline.json provider.json
```

The last command reads only the two [snapshots](../../spec/cli/caller-evidence-v1.schema.json).
The second root selects the dependency in the first workspace. To compare
C declarations in one application, use that application's UID for both
roots. Capture before replacing any sources. Keep the original CLI field
order and limit each file to 32 MiB. Snapshots contain source names,
byte offsets, interface descriptors, private call edges and C declarations.
Share them only with trusted reviewers. The digest detects accidental
changes. It does not authenticate the producer.

The [decision report](../../spec/cli/caller-compatibility-v1.schema.json)
lists recorded calls into the provider from other packages and direct
calls to its C declarations. Each location refers to the baseline.
Private helper calls and declared release links contribute to the
reachable C contracts. Result parent indices are zero-based. Equal
entries in the optional `ownerSlots` array identify arguments proven to
share one owner. For example, moving a requirement on `result.ok` from
slot 0 to slot 1 preserves a call passing the same owner twice. Separate
owners require a caller change or a new proof.

- `compatible` requires matching input and output signatures, no additional
  effects or path-specific live parents, and preserved cleanup obligations.
  Formal parameter names are irrelevant.
- `incompatible` identifies a counterexample. Changing a conditional
  consumer to an unconditional one changes
  `dispose.parameter[0].status-nonzero` from `unchanged` to `consume`.
- `manual` covers missing or inconsistent evidence, no relevant calls,
  differing targets, SDKs, layouts, signatures, unproven origins, and
  unresolved paths. Review these before accepting a replacement.

A comparison returns 0 only for compatible calls. Both other outcomes
return 1, with a known incompatibility taking precedence. Invocation and
input errors use the existing CLI errors. Existing diff modes are unchanged.
This check covers recorded ownership assumptions only. Verify native ABI,
headers, library behavior and the rebuilt application separately. To roll
back, restore the old provider, headers and lock file together.

## Reusing shared reads across calls in 3.4

The Go CLI offers an experimental LLVM pass for x86-64 Linux. Capture the
application's [caller evidence](../../spec/cli/caller-evidence-v1.schema.json)
outside the source tree, then select the pass explicitly.

```sh
fairyc ownership-diff --callers . > calls.json
fairyc emit --ir > baseline.ll
fairyc emit --ir --reuse-loads calls.json > candidate.ll
fairyc inspect --release --optimization-report --json --reuse-loads calls.json
fairyc build --backend native --release --cache --reuse-loads calls.json
```

For example, define a reader in `src/lib.fy`.

```fy
export read(a: view i32) -> i32 { return *a }
```

Call it from `src/main.fy`.

```fy
use lib as lib

sum(a: view i32) -> i32 {
    first := *a
    middle := lib.read(a)
    return first + middle + *a
}

main() -> i32 {
    x := 14
    return sum(view x)
}
```

The last read of `*a` can use the first value. The call, overflow checks
and trap edges remain. Compare the emitted loads and the per-function
`reusedBorrowLoads` counter, which also counts existing local reuse.

The first implementation accepts one direct call to an exported leaf
in another module or package. Both functions take one shared scalar
parameter and return a scalar. The compiler matches the recorded call
site, target, SDK and both v7 identities. It independently checks the
current verified MIR and source safety scopes before lowering separate
units. The snapshot cannot prove memory behavior on its own. No inlining
or extra alias attributes are required. Binary-only providers without
verified definitions are ineligible.

Writes, escapes, other calls, callbacks, raw or atomic memory operations,
unsafe scopes and resource cleanup in either function prevent reuse.
The value cannot cross a join. Incomplete or stale evidence leaves the
ordinary path in place. An unreadable file or invalid JSON is an input error.

The final cache includes the selected snapshot and pass revision.
Optimized IR keys include the revision, parameter and both interface IDs.
Omit `--reuse-loads` to return to ordinary code generation without clearing
the cache. Keep the pass disabled by default. A single microbenchmark does
not establish a gain for other workloads, targets or whole-module builds.

## Read-only migration plans

Both adjacent steps (1 to 2 and 2 to 3, language revisions 21 through 23)
accept `--check --json`. The command writes one
[`fairyc.migration-plan/v1`](../../spec/cli/migration-plan-v1.schema.json)
object to stdout and retains the text check's exit codes, including 1 for
pending edits. Inspect `ready` before planning a separate write. The write
rechecks the workspace and never consumes a saved plan. JSON is unavailable
with `--write`.

`comparison` is `equal` or `different` only when both MIR programs verified.
An `unavailable` comparison means verification or staging could not finish.
The top-level `reason` carries diagnostics, including failures after an equal
comparison. Each difference names the source, function, field path, old
and new values and review reason. Indices are zero-based. Cleanup targets
use the resource ordinal and type so source offsets may change freely.

`files` lists changed inputs computed so far with SHA-256 digests, including
`fairy.lock` when available and changed. An empty prior digest means a new
file. A blocked plan can be partial. No backup is created by a check.
Only local workspace members are converted.

For 22 to 23, an existing `.fairyc-v2-backup` blocks both checks and writes.
Even when `comparison` is `equal`, the plan then reports `ready: false` and
exit code 7. Review the previous migration and move its backup outside
the workspace before retrying. A successful check does not reserve the
backup path. If an input differs at publication, compare the retained
originals with the workspace before retrying. The writer attempts to
restore earlier changes and reports rollback conflicts separately.

If one module fails language 23 ownership checks, the plan may already
list manifest and lock hashes. No edits are applied. Review the named
boundary in a separate copy, including the ownership of foreign returns
and resource cleanup, and run `fairyc check` there before adopting it.
