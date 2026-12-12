# ADR 0587 – Incremental builds and editor checks

Fairy C 1.12 extends the local reuse rules of ADRs 0574 and 0581.
Existing source, native locks and command schemas remain valid.

## Locked release images

On Linux AMD64, eligible GCC builds with `--release --locked` may
reuse the published executable. The workspace and native lock are
checked before lookup. The key includes the selected profile, compiler
arguments and expected native digest, even when a single lock contains
all profiles. A hit also requires matching compiler identity, dependency
evidence and executable SHA-256. The record stores evidence only.

An unlocked release, debug build, explicit native timeout or
`--verify-native` request bypasses image reuse. Unsupported GCC environments
also bypass it. Use `build --locked --release --explain-cache` to inspect
the decision. A verified hit has an empty native call map.

## Mixed modules

On ordinary persistent package misses, mark modules with inline bodies
or lifted closure targets and walk reverse imports transitively. Only
independent modules can supply cached MIR in this mode. Their keys omit
the package-local inline digest while retaining public interface and
dependency hashes. Whole-package hits still use full reassembly when
all packages match. The compiler verifies the assembled program against
current inline and closure sources. State transactions and layouts,
generic specialization caches and signed bundle admission keep their
existing rules.

## Editor checks

For clean body-only edits the editor keeps generic aggregate declarations
and SDK storage owners together with generic functions and edited modules.
It follows callers and includes their dependencies before checking the
subset with normal workspace authority. It merges verified facts only.
A changed declaration, incompatible snapshot, whole-workspace closure
or failed subset check requires a full check. This does not enable new
source syntax or grant storage privileges to application packages.
