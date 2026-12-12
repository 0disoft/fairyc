# ADR 0588 – Review C ownership paths

Fairy C 1.13 extends the direct binding rule in ADR 0577 and adds an
optional report to ADR 0582. Language 21, SDK 2.0.0, lock formats and the
ownership slot encoding stay unchanged.

## Acquisition and cleanup

Bind a foreign acquisition directly. The compiler follows its named raw
output through the rest of the block. Each non-null owned output must
reach a single-field resource with consuming cleanup or an unconditional
consumer. A transfer returns the binding to normal move checking.
The analysis joins alternatives from `if` and `switch`, checks explicit
returns and the error exit of `?`, and treats a short-circuit operand as
optional. It checks the success edge of `@ffi_out_owned_success` when an
immutable status is compared with zero. An ordinary `@ffi_out_owned`
can produce a handle on failure. Returning on a nonzero status alone
does not discharge that obligation.

Cleanup can call consumers in mutually exclusive branches. Two consuming
calls on one path remain an error. A null guard can exclude an absent
handle. Loops, assignments and unrecognized pointer uses while an
obligation is pending can make the result unknown. Use the original
immediate adoption pattern when a new transfer cannot be proven.
The existing dependent-resource checker still prevents a parent from
closing before a live child.

## Review a trusted adapter on Linux AMD64 GCC

From the respective example directory run

```sh
fairyc ffi-check sqlite --header native/sqlite_adapter.h --ownership-report
fairyc ffi-check stream --header native/zlib_adapter.h --ownership-report --strict
```

The report follows successful workspace verification and a C signature
probe. It lists declared contracts, acquisition sites, cleanup fields
with consuming calls, and declared child dependencies in the selected
module. Locations use a source path and a zero-based byte offset.
An unchecked declaration is included in the signature probe and marked
`@ffi_unchecked` in the report. The original command still rejects it.

* `verified` means the source obligation is discharged on the analyzed
  paths. Acquisition and cleanup are separate obligations.
* `missing` means an exit can leave a pending obligation.
* `conditional` means consumption depends on a successful C status.
  SQLite's database close has this contract. Its statement finalizer and
  the zlib stream end consume unconditionally.
* `unknown` indicates a path outside the supported analysis.

Strict review fails on unchecked declarations or any reported obligation
other than `verified`. A rejected program, including duplicate consumption,
must be diagnosed with `fairyc check` before a report can be produced.
The report covers the selected module only. Review other modules
separately. It cannot prove external implementations, arbitrary aliases,
retention lifetimes or the behavior of a failing conditional consumer.
Omit both new flags to restore the previous header check.
