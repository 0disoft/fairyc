# Public interface hash v6

Language 21 keeps the [v5](public-interface-hash-v5.md) layout and ordering.
The version byte becomes 06. After each item's must-use flag, encode two
length-prefixed strings in order, empty when inapplicable.

1. Borrow origin is `Param(n)`, `RegionParam(n)`, `Static` or `none`, followed
   by `/mutable=true|false/subview=true|false`. The index is zero-based. Distinct sources from separate return sites are joined with `|` in summary order, with repeated static origins collapsed.
   A tagged result that never produces its borrow has origin `none`.
   For a dependent resource factory, this slot instead holds `DependsOn(n)`
   as specified in [ADR 0578](../adr/0578-dependent-resources-and-ownership-review.md).
2. Foreign ownership is `unchecked` or comma-separated modes in declaration
   order with a final result slot. Non-pointer slots are empty. The mode
   spelling omits the source prefix `ffi_`.

The ordinary hash uses `fyif6-sha256-`. Generic descriptors bind that hash
under `fairyc.generic-public-interface/v1` and use `fygif1-sha256-`.
Parameter renaming preserves identity. The mode, origin index and subview
participate in dependency invalidation. Cache-key v5 already frames the
interface domain. MIR versions 3 and closure-values/2 and type context 3
prevent stale reassembly. Restore by recompiling from source.

See [the manifest](../../spec/fixtures/module-interface/manifest-v6.json)
and [ownership hash tests](../../internal/moduleinterface/ownership_test.go).
