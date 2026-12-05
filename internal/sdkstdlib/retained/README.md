# Retained SDK sources

`stage0.87` contains the core and optional vector sources from
`internal/sdkstdlib/sources` at `74f765e0890d5e2286bddcbc02b57915b04ed02b`.
The snapshot uses `fairyc-language/20` and `fairyc-runtime/0`. Keep its files
byte-for-byte so the compiler can resolve existing SDK and lock identities.

Before replacing a default SDK that existing locks depend on, retain its exact
core and optional source trees, register the retained version, and verify the
old lock with the new compiler. The compiler must also support the retained
bundle's language and runtime ABI.
