# Fairy C SDK 1.0 compatibility candidate

SDK `1.0.0-rc.1` uses the exact `0.9.0` Fairy source bytes for core, core plus
`std::json`, core plus `std::vec`, and core plus both. Each shape keeps its
source digest. The version participates in the package instance ID, so a lock
that selects the candidate gets a new SDK instance. The SDK identity remains
`fairyc-sdk-stdlib/0`, the language remains `fairyc-language/20`, and the
runtime ABI remains `fairyc-runtime/0`.

SDK `0.9.0` remains the default. The compiler still resolves existing
`stage0.87` through `stage0.90` locks and SemVer pins against their exact
bundled bytes. Promotion to SDK `1.0.0` is a separate release decision.

## Compare the contracts

```sh
fairyc experimental sdk-contract 0.9.0 > baseline.json
fairyc experimental sdk-contract 1.0.0-rc.1 > candidate.json
```

Both commands emit `fairyc.sdk-contract/v1` without reading a workspace or a
lock. `bundles` lists the optional imports and source digest for each complete
bundle. `modules` lists public declarations, written signatures, declared
effects, record fields, and enum variants with their payload fields. Variant
and field order follows source order. Fields of opaque resources stay private.
`behavior` lists selected contract promises verified by targeted regressions,
including allocation, error order, ownership return, and output preservation.
`allocation` describes SDK heap allocation. `unspecified` makes no allocation
promise for that operation. An API without a `behavior` row still has the
contract defined in its owning source and runtime documentation.

The current comparison changes only the report version. The source and behavior
contracts are backed by the [runtime and standard library reference](runtime-stdlib-v0.md).
`fairyc sdk info --json` continues to report the default SDK under its existing schema.

## Try the candidate in a locked workspace

Start from a verified `0.9.0` lock in a workspace that imports the SDK. Apply
the candidate in a separate branch, checkout, or copy.

```sh
fairyc check --locked
fairyc experimental sdk-pin 1.0.0-rc.1
fairyc check --locked
fairyc build --locked
```

`sdk-pin` reads and verifies the baseline lock, checks the chosen SDK with the
same production sources, and publishes the replacement lock only after a
successful check. A missing or stale lock, a workspace with no SDK imports,
or source diagnostics prevent publication. An unchanged pin does not rewrite
the file. Continue to use `--locked` to select the candidate. Ordinary
unlocked commands use the default SDK and may refresh the lock accordingly.

Use the same compiler to select `0.9.0` again with `fairyc experimental
sdk-pin 0.9.0`. With unchanged inputs this restores the original lock bytes.
Use a compiler that bundles the candidate to open a candidate lock.

## Release evidence

The [local validation procedure](../../VALIDATION.md#local-sdk-10-candidate-check)
covers Windows AMD64 and Linux AMD64, including the original retained locks,
the four candidate bundles, and the independent package consumer restored
from a signed review bundle. Use a clean Brownie C snapshot to repeat its
baseline locked build, change only the SDK pin in that snapshot, and run its
host-specific CLI regression suite. Native proof on other targets and final
SDK 1.0 publication remain separate.
