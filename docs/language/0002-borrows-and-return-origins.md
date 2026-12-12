# Borrows and Return Origins

[ADR 0578](../adr/0578-dependent-resources-and-ownership-review.md) defines the 1.1 dependent resource and ownership review contracts.

For language 21, [ADR 0577](../adr/0577-language-21-ownership-and-explicit-locks.md) takes precedence over the earlier ownership, SDK and lock rules below.


- Status: Draft Stage 0 contract
- Product source: `docs/product/02-spec.md`
- Decision source: `docs/adr/0003-stage-0-safety-boundary.md`
- Semantic fixtures: `spec/fixtures/semantic/manifest-v0.json`

## Borrow kinds

`ref T` is a non-null shared read-only borrow. `ref mut T` is a non-null exclusive mutable borrow.
Neither kind owns the referent. Nullability is expressed with `Option<ref T>` or a raw pointer.

## Hidden origins

The compiler tracks a `BorrowOrigin` that is not part of source syntax:

| Origin | Meaning | May be returned safely |
| --- | --- | --- |
| `Static` | Static storage with program lifetime | Yes |
| `Param(i)` | Borrow derived from parameter `i` | Yes, as the function's single input origin |
| `RegionParam(i)` | Allocation or borrow derived from region parameter `i` | Yes, as the function's single region origin |
| `Local(scope)` | Borrow derived from a local owner | No |
| `RawUnknown` | Provenance entered through raw or foreign memory | No safe return without an explicit unsafe wrapper proof |

`Param(i)` is assigned only when an already-borrowed parameter is propagated. Directly borrowing
a by-value parameter with `ref parameter` borrows its callee-local stack storage, so its origin is
`Local(parameter)` and returning it is `E2102`.

`Static` may be shortened to an expected parameter or region origin. Origins are never lengthened.

UTF-8 string, byte-string, and C-string literals produce immutable compiler-owned storage with `Static` origin. The source language has no explicit lifetime spelling for that origin; it is tracked as the same hidden fact used for other program-static storage.

## Local loans

Stage 0 loans are local and end after the last proven use in the current function. A shared loan prevents mutation or move of the borrowed root. A mutable loan prevents every competing access to that root.

Place overlap is deliberately coarse. Borrows of different fields of the same root are treated as borrowing the whole root. Field-disjoint borrowing and two-phase borrows are deferred until real APIs justify their diagnostics and analysis cost.

ADR 0391 implements shared field-address projection from local/by-value places and
existing shared aggregate references, including nested fields. A local root keeps
its local origin; projection through a shared reference retains that reference's
origin and loans. Resource field privacy is unchanged, and no intermediate field
value is copied or moved. Owned call-result temporaries remain outside this executable slice. ADR 0445
admits mutable plain struct field projection below. ADR 0446 also admits explicit
shared field projection through named mutable plain struct references.

ADR 0394 admits plain assignment to a direct `i32`, `u8`, `u32`, `usize`, or `bool` field of
a mutable local struct/resource or an existing `ref mut` aggregate receiver.
The right-hand side evaluates once and must have the exact field type. Resource
privacy, moved-owner checks and whole-root loan conflicts remain enforced.
Copying an inert aggregate retains value semantics, including when that value is
stored inside another aggregate; assigning through a borrow changes its referent.
ADR 0412 also admits checked compound assignment to these direct integer fields.
The receiver and its old field value are selected before the RHS runs once;
arithmetic failure traps before the field store. Exact types and whole-root loans
remain enforced. Boolean arithmetic is not admitted.
ADR 0442 also admits nested scalar-field `=` and checked integer compound
assignment through named mutable locals or existing `ref mut` receivers. The
root and all nested records must form the nonempty acyclic scalar-leaf struct
graph of ADR 0441. Each ancestor is a stored struct field; there is no traversal
through a reference, pointer, array index, call result or resource root.
Grouping a named place is allowed. A selected mutable-reference receiver keeps
its original loan through the RHS and final store; rebinding a `var ref mut`
on the RHS does not retarget the selected nested store. Compound assignment
reads the old scalar before the RHS runs once and traps before writing on failure.
Shared roots, immutable roots and active whole-root/sibling field loans forbid
writes. ADR 0443 admits exact-type whole-struct `=` replacement at direct or
nested fields when both root and replacement belong to the ADR 0441 plain graph.
The complete RHS evaluates once before storage; failure performs no final
replacement, while any earlier RHS side effects remain. Reference
selection and whole-root loans follow the rules above, including direct aggregate
stores. Named-local root replacement during the RHS still stores to that local.
Other aggregate-field replacements remain source-located unsupported lowering.
The older direct non-`repr(C)` one-`usize`-field inert struct exception is retained.
Shared field reads and borrows retain the separate projection boundary above;
field stores alone do not admit mutable field borrows. ADR 0445 additionally
admits `ref mut root.field` and nested/grouped field places from named mutable
locals or existing `ref mut` struct references when the root forms the ADR 0441
plain graph. The field is a plain struct or scalar leaf. The address selects
stored fields without copying. Each child retains a whole-owner exclusive loan
and a child generation: parent/root/sibling/parent-alias access waits until the
last retained child/alias/descendant use. Returned and tagged children retain
parameter origins and generation status; local owner escape remains rejected.
Resource/nonplain/indexed/call-result/pointer/dereference roots and simultaneous
mutable siblings remain closed. Scalar children use existing dereference stores;
struct children use existing field stores and ADR 0452 whole dereference stores.

ADR 0446 admits explicit `ref parent.field` and nested/grouped stored field
projection through a named `ref mut` plain struct reference. The root satisfies
ADR 0441 and the projected leaf is a scalar or plain struct. Lowering shortens
the named root to a shared reference before selecting field addresses; no
intermediate value is copied. Shared children, aliases, descendants and returned/
tagged values retain the selected owner origin. Parent/parent-alias/sibling/root
referent writes wait until the last retained shared use; shared reads and shared
siblings may coexist. Exclusive call arguments conflict in either source order.
Descriptor rebinding follows existing origin replacement: an earlier child stays
on its originally selected owner, and protects that referent after the parent
selects another owner. Local/multiple-origin escape remains rejected. Resource,
nonplain, indexed, call-result, pointer and dereference roots are outside this
new mutable-root form. Implicit whole-reference binding/return conversion remains
closed, while ADR 0414's shared call conversion is unchanged.

ADR 0401 admits plain `*slot = value` for a named `ref mut` to `bool`, `u8`,
`i32`, `u32`, or `usize` (and ADR 0410 `i64`). The exclusive loan remains live
while the right-hand side is evaluated once; competing borrows, direct owner reads, and moves are
rejected. A read through the same reference is allowed. `Vec.at_mut<i32>` may
therefore update its selected element without copying or resizing the vector.
Compound dereference assignment and temporary reference targets remain
unsupported; ADR 0452 separately admits plain struct replacement. Mutable plain
struct field-address projection is admitted separately by ADR 0445.

Passing an existing mutable borrow to a call creates a call-bounded reborrow when the parameter is
`ref mut T`. The original borrow becomes usable again after the call's last use. Returning, storing,
or assigning the borrow to a longer-lived destination is not a call-bounded reborrow and must
satisfy the ordinary origin and escape rules.

ADR 0414 additionally permits an existing `ref mut T` as an internal `ref T`
call argument or shared method receiver for the exact same referent. Earlier
arguments remain held through later argument evaluation; overlapping mutation
is E2101 in either order. A returned shared reference, its aliases and tagged
payload keep the original origin and freeze the parent and whole owner until
their last use. Afterwards the parent may be edited again. This call-only
conversion does not relax direct binding, assignment, return or escape rules.

ADR 0415 admits `view[start..end]` for an existing `ref mut u8[]`, producing
another `ref mut u8[]` with the same owner and origin. Bounds may be omitted;
the receiver and explicit bounds evaluate once in source order and trap unless
`start <= end <= len`. The child retains a distinct exclusive loan generation.
Its parent, parent aliases and original owner cannot be accessed before the
child's last use; the child and its descendants retain access. Returned and
tagged children preserve that restriction. Disjoint sibling intervals are not
proven, so retained siblings remain rejected even for numerically disjoint
ranges. Shared byte slicing keeps its existing result and lifetime behavior.

The first executable array-view bridge permits a direct shared borrow of an admitted `u8[N]`
place where `ref u8[]` is already expected. It retains the place's origin and loans the whole array.

ADR 0430 adds the corresponding shared `i64[N]` to `ref i64[]` bridge. Length,
indexing and half-open slicing count i64 elements and preserve the whole-owner
loan, including shared aliases/siblings, nested slices and parameter-derived
returns. Empty end slices are permitted. The receiver stays borrowed while
explicit indices/bounds evaluate. Owner mutation waits until the last retained
use; local/by-value-parameter escape remains E2102. Owned unsized slices remain
unsupported. ADR 0433 adds exclusive fixed-array i64 views below. No i64-to-byte
reinterpretation is implied.

ADR 0431 adds the SDK `std::vec::view_i64(ref Vec<i64>)` initialized-prefix
view with the same whole-owner loan. All mutating vector operations, replacement
and move are rejected until the last retained view/subview use, even when a
reserve or truncate would leave the allocation unchanged. Obtain a new view
after growth. Parameter-derived and tagged returns retain the vector origin;
local-owner escape remains rejected. There is no generic or mutable vector
slice conversion.

ADR 0432 admits `for (let i64 value in view)` for a named immutable `ref i64[]`
local or parameter. It snapshots length, visits checked indices in order and
copies an immutable item into body scope. The shared owner is held until loop
exit, including bodies ending with break/return/propagation. Mutation or move
inside the body is rejected; mutation after exit follows ordinary later-use
rules. Named array/Vec subviews are eligible. Direct collection values, mutable
items, mutable view bindings and expression-valued iterables are not admitted.

ADR 0433 admits `ref mut i64[]` from a mutable `i64[N]` place with explicit
`ref mut data`, including checked element stores/compound assignment and
exclusive half-open subviews. Lengths and offsets count elements. It reuses
ADR 0415's whole-parent freeze, alias generations, last-use release and
parameter-derived return summaries. Retained siblings remain rejected even
when disjoint; shared readers require a shortened shared reborrow. Vec mutable
view conversion and mutable for-in iteration are covered separately by ADR 0434-0435.

ADR 0434 adds `std::vec::view_mut_i64(ref mut Vec<i64>)` over the initialized
prefix. The root loan freezes other vector access until the last retained
view/subview/alias use, including structural changes that would not reallocate.
Derived and tagged returns preserve owner origin. Growth requires releasing the
old view and obtaining a fresh one. Generic mutable Vec slices remain unsupported;
ADR 0435 admits mutable u8/i64 view iteration below.

ADR 0435 extends the named-view for-in form to exact `ref mut u8[]` and
`ref mut i64[]` immutable bindings and parameters. Items are immutable scalar
copies; stores use explicit indices through the view. Length is snapshotted,
but each indexed load observes earlier stores. Loop-held exclusive loans block
owner mutation, reallocation, replacement and consuming moves through early
exits. Ordinary child/shared reborrow rules still apply inside the body; the
loop hold itself is not a shared reborrow. Mutable descriptors, reference items
and expression-valued iterables remain unadmitted. Both byte/i64 shared and
exclusive loops hold owners until exit, including before return/propagation.

ADR 0436 adds `std::vec::view_u8(ref Vec<u8>)` and
`std::vec::view_mut_u8(ref mut Vec<u8>)` over the initialized byte prefix.
Shared/exclusive owner holds, short reader reborrows, child/sibling generations,
returned/tagged origins and post-release growth follow the same i64 view rules.
The existing u8 for-in form applies to these named views. No generic vector
slice conversion or reinterpretation of other Vec element types is admitted.

ADRs 0437-0438 extend matching fixed-array and SDK initialized-prefix Vec views
to i32/u32/usize. Shared/exclusive forms retain the same owner, return-origin,
subrange and sibling rules. All five integer element types support named
immutable-descriptor for-in with copied items; the owner stays held through every
loop exit and indexed writes affect later loads. Owned unsized slices, bool
views, exclusive or owned aggregate slices, element reinterpretation and implicit
Vec conversion remain unsupported. A shared `ref T[]` exists for an actual
nonempty nominal struct whose fields are all plain scalars; a `bool` field is
admitted, but a bare `ref bool[]` view is not. Indices count elements. SDK
helpers are `view_i32`/`view_mut_i32`, `view_u32`/`view_mut_u32`,
`view_usize`/`view_mut_usize`.

ADR 0439 adds the shared `std::vec::view<T>(ref Vec<T>) -> ref T[]` over the
initialized prefix of `Vec<T>`. `T` may be one of the five existing integer
elements (u8/i32/i64/u32/usize), which aliases the current per-type integer view,
or an actual nonempty nominal struct with scalar leaves, including nested structs
under ADR 0441. For a nominal element the slice cannot reinterpret a `Token` view
as a same-layout `Other` view; array/resource/borrow/pointer/enum/Option/Result
fields at any depth and owned slices are rejected. ADR 0448 separately admits
exclusive nominal views; this paragraph describes the shared view. An index
copies one struct value and `view[i].field`
reads are allowed, while element and field stores are rejected; a copied mutable
local survives an owner clear, and a `var ref Token[]` binding may still be
reassigned to another view. Owner holds, returned/tagged origins, subrange and
sibling rules reuse ADR 0415.

ADR 0440 admits copied-value `for (let Token item in view)` for a named immutable
shared struct-view descriptor or parameter. The exact scalar-field nominal item
must match the view; imported qualified names resolve normally. Length is
snapshotted once and each iteration performs a checked struct-value read. The
whole owner loan stays held through nested loops and break/continue/return/error
propagation, and is released at the written loop exit. A body may make a mutable
local copy of the item, but cannot modify the shared owner. Reference items,
mutable descriptor iterables, call/slice-expression iterables and implicit Vec
iteration remain outside this slice form; integer iteration rules are unchanged.

ADR 0441 extends these shared views and copied-value loops to acyclic nested
structs. Every reachable struct must be nonempty, and every leaf must be one of
`bool`, `u8`, `i32`, `i64`, `u32`, `usize`. Repeated sibling types are allowed;
self/indirect cycles and missing definitions are rejected. Indexing and iteration
copy the entire element including nested fields; no nested loan is introduced.
The owner loan, nominal identity, bounds and mutation rules above are unchanged.

ADR 0448 adds `std::vec::view_mut<T>(ref mut Vec<T>) -> ref mut T[]` for the
same integer/plain nominal element families. Whole-element `view[i] = value`
requires the exact nominal type and copies the entire element. Indexed reads
copy values. Exclusive whole-owner holds, checked subviews, short shared-call
reborrows, returned/tagged origins and ADR 0415 generations apply until last use.
Receiver/index bounds are checked before RHS evaluation; a terminating RHS has
no store or continuation. Indexed field stores/borrows and mutable struct-view
for-in remain closed in this unit. SDK stage0.85, language /20 and runtime /0.

ADR 0449 adds checked indexed plain struct field stores and shared/mutable
field references. ADR 0450 admits `for (let ref mut Token item in items)` over a
named immutable mutable struct-view descriptor. Each item borrows the stored
element, and its live exclusive generation freezes parent/aliases until last
use. The whole owner stays held through all loop exits; returned/tagged item
references retain origin and generation. Direct element borrows and whole
nominal dereference assignment are added by ADRs 0451 and 0452; temporary
iterables remain closed. Shared struct views keep copied-value iteration. SDK stage0.85, language /20, runtime /0.

ADR 0451 extends the same named plain struct views to direct `ref items[i]`
and `ref mut items[i]` element references, including grouped places, bindings,
call arguments and parameter-origin returns. Shared views cannot produce
exclusive references. Exclusive child generations freeze parent/aliases until
last use; shared children block writes while live. Bounds dominate address
creation, the index runs once, and receiver selection survives index-time
reassignment of a mutable descriptor binding. Ordinary indexed values and
`*item` reads still copy. Temporary descriptors and fixed-array struct views
stay closed; integer element references are separately added by ADR 0453.

ADR 0452 admits `*target = value` through a named (optionally grouped)
`ref mut T` where T is a nonempty acyclic plain struct with scalar leaves.
The RHS has the exact nominal type and is copied, including nested structs.
The selected reference is saved before RHS effects, so rebinding the reference
variable does not retarget the store. Source Flow holds its original loan
through the final store. Live shared/exclusive children still block replacement;
reads through that reference and transient shared children ending before the
store are allowed. A terminating RHS performs no store. Resources/nonplain
graphs, shared receivers, compound stores and temporary roots remain closed.

ADR 0453 admits the same named-view element places for u8/i32/i64/u32/usize.
Shared/mutable references select stored cells without copying; static byte data
can produce only shared u8 references. Descriptor selection precedes the index,
which runs once under checked bounds. Actual receiver/index types and exact
reference kinds are verified. Existing parent freezes, shared write holds,
call/return/tagged origins and escape rules apply. Scalar dereference stores
snapshot the named receiver before RHS effects, including reference rebinding.
Temporary descriptors remain closed. Fixed arrays can first convert to named
integer views. ADR 0454 subsequently admits mutable integer reference for-in
loops; ADR 0455 admits direct named integer array element references.

ADR 0454 admits `for (let ref mut T item in values)` for exact
u8/i32/i64/u32/usize items over named immutable `ref mut T[]` descriptors.
The descriptor's length is saved once; each iteration borrows the stored cell
under checked bounds. Last use releases the exclusive child; the whole owner
stays held through the written loop exit, including break/continue/return and
Result propagation. Returned item references retain their source origin and
child generation. Shared sources/items, mutable descriptor bindings, temporary
iterables and direct array roots remain closed. Copying `*item` still copies.
Independent owners may be iterated in nested loops; indices do not prove
exclusive sibling disjointness.

A mutable local containing a safe borrow may be reassigned. Flow evaluates the
right-hand side first and then replaces the target's origin and retained-loan set. Each direct
borrow creates a loan generation; copying a borrow preserves that generation, so replacing one
alias does not release an owner while another alias can still reach a later use.

The unsafe built-ins `str::from_raw_parts(owner, data, length)` and
`CStr::from_raw_parts(owner, data, storage_length)` require `owner` to be a shared safe borrow. The
returned view copies the owner's hidden origin and retained loans; the raw pointer contributes no
origin. A safe wrapper therefore returns `Param(i)` only when its owner argument already has that
origin. Moving the owner through a by-value resource call before the view's last use is `E2105`.

`if` and `switch` analyze each branch with an independent borrow environment and join only reachable
exits. Equal origins compact to one fact. Different possible origins remain a disjunction and a
return of that value is `E2103`; source order never chooses a winning branch. Loan liveness is also
path-aware, so a use in one branch does not keep an unrelated mutually exclusive branch's owner
borrowed.

For `while`, Flow joins the initial entry, reachable fallthrough, and nearest-loop `continue` edges
to a loop-header fixed point. A retained direct borrow uses one canonical static loan-site ID across
analysis rounds instead of creating an unbounded sequence. The converged header and nearest-loop
`break` environments form the post-loop state, including the zero-iteration path. Returning a
post-loop value with different possible entry and iteration origins remains `E2103`. Scalar
predicate correlation and at-least-once loop proofs are not part of this contract.

Every internal borrow-returning function has a compiler-only summary inferred from its reachable
returns: one exact `Param(i)`, `RegionParam(i)`, or static source. Summaries reach a fixed point
through a reverse-call dependency worklist before ordinary Flow checks, so forward declarations,
imported callees, argument reordering, and acyclic wrapper chains do not depend on source order.
At a call, only the selected actual
argument contributes its origin and retained loans; unselected borrow arguments remain
call-bounded. A static summary borrows no argument. A recursive dependency whose result origin
cannot be completely proven remains unsupported instead of inventing provenance.

The same proof follows the single safe-borrow leaf through `Option` and `Result`. Constructing
`.some`, `.ok`, or `.err` retains the selected payload's origin only when that payload contains the
leaf; a payload-free `.none` and the non-borrowing variant retain no loan. A local tagged value keeps
its owner borrowed until that value's last use. `switch` transfers the proof only to the matching
payload binding and removes the binding at the arm boundary. For `?`, the success proof continues
as the expression value while a borrowing failure proof is checked as the implicit early return.
No source-level lifetime or tag-specific annotation is required.

## Return rule

A function may return a safe borrow only when every successful return derives from one origin:

- one declared borrow parameter;
- one declared region parameter; or
- static storage.

Each return expression must have a single origin. Language 21 allows separate returns with different proven sources. Public functions with multiple possible inputs must enumerate the contributing parameters in declaration order with `@returns_borrow(first, second)`. A caller protects all listed inputs. Returning one merged expression with multiple origins remains E2103. The caller must split the function, return an index or tag, copy a value, or use another explicit ownership design.

In Stage 0, a complete return type contains at most one safe-borrow leaf. This applies through `Option` and `Result` payloads.

## Storage and function values

Named `struct` and `resource` aggregates cannot contain safe borrow fields. A safe borrow may exist in a local temporary and in the restricted return shapes above, but it cannot become durable aggregate state.

`str` and `CStr` are compiler-known unsized view types, not ordinary structs containing raw
pointers. Their safe forms are `ref str` and `ref CStr` and retain an ordinary borrow origin.

A function that returns a safe borrow cannot be converted to a function pointer, stored in an interface or dynamic-dispatch table, or used as a callback. Those forms would need the return origin to become part of a first-class function type, which Stage 0 intentionally does not model.

## Self-reference and interior mutability

Safe self-referential aggregates are rejected because moving the aggregate could invalidate its internal reference. Use indices, generation handles, a lexical region with external references, or a narrow unsafe representation.

User-defined interior mutability is not available in Stage 0. `ref T` therefore preserves its
read-only meaning. `Region` is a compiler-known capability with dedicated rules, not a user-definable
exception.

## Raw and foreign boundaries

Raw pointers do not acquire a safe origin automatically. Foreign signatures expose raw pointers and scalar ABI values. Four exact owner-bound built-ins are the only current raw-parts reconstruction path: the two text forms return shared `str` or `CStr` views, while the two byte-slice forms return shared or exclusive `u8[]` views. They take provenance from their separate safe owner argument. The exclusive form additionally requires exclusive owner provenance and mutable data. Every unsafe wrapper must still establish the permitted null-and-zero case, extent, alignment, aliasing, initialization, text invariants where applicable, and lifetime for the duration promised by its safe API.

The C backend must not emit `restrict`, LLVM `noalias`, or related alias promises merely because a pointer came from safe-looking source syntax. Such attributes require proof from the final borrow analysis and are disabled for the Stage 0 reference backend.

## Required diagnostics

Diagnostics must identify the conflicting access, the active loan and its last use, an escaping local origin, a multiple-origin return, a stored safe borrow, and a borrow-returning function-value conversion. When possible, the explanation should recommend copying, splitting the API, returning an index, or using a region.

ADR 0449 admits field stores and shared/exclusive field address projections through named plain nominal views. Indices are evaluated once and checked before address creation; fields and indices retain whole-owner loan rules. See `docs/adr/0449-indexed-plain-struct-fields.md`.

ADR 0455 admits `ref data[i]` and `ref mut data[i]` for named fixed arrays of
u8/i32/i64/u32/usize. Mutable items require a mutable owner binding. References
select original array storage through an internal view, with an index evaluated
once under a temporary owner hold and checked bounds. Exclusive items freeze
the whole owner and aliases until last use; distinct indices do not imply
disjointness. Shared items permit reads but block mutation. Local and by-value
parameter array references cannot escape. Temporary roots, bool/struct arrays,
array fields and direct fixed-array for-in remain closed.
