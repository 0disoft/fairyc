# ADR 0584 – Generic MIR reuse and template contract review

The 1.8 Go CLI keeps language 21, SDK 2.0.0, public interface v6,
lock v2 and existing ABI profiles. The generic disk cache is disposable.
The compiler executable identity isolates incompatible versions.

## Reusing a function specialization

Run `fairyc lock --native` and `fairyc check --locked --cache` in a
workspace using a generic dependency. Add a call requesting another
type argument from that dependency. Refresh the native lock, then run
`fairyc build --locked --cache --explain-cache`. For example, adding
`value<bool>` alongside `value<i32>` can reuse the existing integer
function even when both package keys miss. A final image hit skips MIR.

The specialization address includes the defining package source and
interface, dependency interfaces, compiler and ABI profile, and one
generic plan ID. That ID includes the declaration definition, type
arguments, constraint providers and nested specializations. Sibling
requests do not enter this address. Editing the defining package itself
conservatively invalidates its projections. Type instances have no
standalone function body. State, inline and closure restrictions still
apply. Analysis always checks current sources.

A package record includes source-local numbering. Optional one-function
records share the module projection format and have a combined publication
budget of twice the per-artifact limit per package. Their absence is a
miss. Only package records count toward package hit and store statistics.

Ordinary and generic persistent sessions share lookup accounting, projection
decoding, signature rebinding, local numbering, combined verification,
recovery and publication accounting. Capability selection stays with each
session. When partial reuse is enabled the same path handles complete hits
to preserve the C emitted for native locks. A rejected combination discards
the observed candidates and lowers from source. Omit `--cache` to bypass
MIR reuse or remove the disposable build/fairyc-check-cache-v1 directory.

## Template review

`fairyc ownership-diff --templates before after` includes public function
templates in reachable local packages. The v2 report preserves ordinary
ownership changes. It compares written parameter and result types,
mutability, unsafe status, binder count and declared return origins.
Type parameters become positional placeholders such as `$0`.
`@returns_borrow(x)` becomes `Param(0)` when x is the first parameter.
Adding a concrete call does not add a public template.

This is a source declaration comparison. Named paths retain their written
qualification. It does not infer undeclared origins, validate unused bodies,
compare generic type layouts or prove behavioral compatibility.
Omit the flag to retain the v1 report and its rejection of public function
templates.
