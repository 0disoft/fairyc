# Retained SDK sources

- `stage0.87` contains the core and optional vector sources from
  `internal/sdkstdlib/sources` at `74f765e0890d5e2286bddcbc02b57915b04ed02b`.
- `stage0.88` contains the same source set from `3f57a78ade0e1bdc9a9c1bc24852023a4d919f6c`.
- `stage0.89` contains the same source set from `2992750dcf938d55ce6ebaf996ec9871d96a5f5b`.
- `stage0.90` contains the same source set from `abde5783`, immediately before
  SDK `0.1.0` adopted those bytes as its first independently versioned bundle.
  The `0.1.0` and `0.2.0` entries share this immutable snapshot because all
  three versions have identical core and optional source bytes.
- `0.3.0` contains the core and optional vector sources from `695d47ef`.
- `0.4.0` contains the core and optional vector sources from `a85fba3c`.
- `0.5.0` contains the core and optional vector sources from `e1f044b2`.
- `0.6.0` contains the core and optional vector sources from `aff58cce`.
- `0.7.0` contains the core and optional vector sources from `f1dbc1ba`.
- `0.8.0` contains the core and optional vector and JSON sources from `e70bd75d`.

These snapshots use `fairyc-language/20` and `fairyc-runtime/0`. Keep their files
byte-for-byte so the compiler can resolve existing SDK and lock identities.

Before replacing a default SDK that existing locks depend on, retain its exact
core and optional source trees, register the retained version, and verify the
old lock with the new compiler. The compiler must also support the retained
bundle's language and runtime ABI.
