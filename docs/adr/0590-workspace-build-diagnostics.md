# ADR 0590 – Workspace and build diagnostics

Fairy C v1.15 adds two opt-in diagnostics to the Go CLI. The default
doctor, cache explanation, build receipt, language and lock formats stay
unchanged.

## Diagnose before writing

Run `fairyc doctor --workspace --deep` in a trusted executable project.
This uses the same source comparison and all-profile native preparation
as a dry run on Linux AMD64 GCC. The current SDK is used as for prepare.
The doctor never updates fairy.lock. Inspect the proposed refresh with
`fairyc prepare --all --dry-run` before accepting changed dependencies.
Only development and release are probed. Debug and verified-local builds
have separate policies.

## Compare successful builds

Run `fairyc build --locked --explain-cache=v2` twice in the same root.
A first observation reports `unknown`. An eligible repeat can report
`unchanged` with `image` set to `hit` and empty `calls`. Edit an input,
review and refresh the lock, then repeat the command. Compare the result
with the last successful eligible v2 observation in the same user cache.
Profiles share the baseline so switching profiles can show changes.

- `source`, `dependencies` and `sdk` group the root, other packages and SDK
  source and manifest identities.
- `options` includes the selected native profile, locked mode and MIR cache
  choice. `lock` covers the workspace lock digest.
- `native_inputs` covers declared native inputs. `headers` covers the ordered
  .h dependency evidence collected during locked native compilation. Different
  profiles can include different headers even when no file was edited.
- `compiler` covers the Fairy C build identity. `toolchain` covers the native
  compiler identity and available locked tool digests.

The changed groups describe observed differences. The image reason still
identifies validation failures such as replaced output. Bypassed, failed
or incomparable observations can report `unknown`. A failed build does
not replace the comparison baseline. The bounded diagnostic store retains
category digests only. Concurrent builds can lose a baseline. Losing this
history never grants or denies image reuse.
