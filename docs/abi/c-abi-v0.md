# C ABI v0 and Target Model

- Status: Draft Stage 0 contract
- Product source: `docs/product/02-spec.md`
- Decision source: `docs/adr/0006-c-abi-v0-and-first-conformance-target.md`

## Target status

The first planned conformance target is `x86_64-linux-gnu`. Hosted layout, bidirectional C ABI,
runtime, and generated-source probes pass for the subset through F2-6. The [hosted F2-6
receipt](../development/phase2-target-scope.md#hosted-f2-6-receipt-2026-10-23) at `9e1500e1` covers
the expanded floating-array probe and passed all nine jobs. The previous F2-5 receipt and the
historical F1–F3 receipt are linked from the [phase status](../development/phase-status.md). The
target evidence in
`internal/target/spec.go` retains `complete-runtime` and `complete-standard-library` as missing.
The Linux `emittable`, `conformant`, and `supported` flags remain false;
maintained distribution remains a separate support requirement.

[ADR 0474](../adr/0474-linux-toolchain-baseline-and-provisioning.md) now defines the
[reference toolchain and setup](linux-toolchain-v0.md). The implementation checks compiler/libc
version floors and the native target; the existing native CI job provisions that environment.
[Linux job 119130288187](https://github.com/0disoft/fairyc/actions/runs/39571134661/job/119130288187)
at `e2aba615a2063202398eb5b295bfdd24d3aad4e4` passed provisioning and native fixtures, fulfilling
both toolchain evidence markers for the bounded Ubuntu 24.04 amd64 profile.

Target claims use three levels:

- `emittable`: the compiler can emit constrained C for the target profile;
- `conformant`: all declared language, layout, bidirectional C ABI, runtime, and toolchain fixtures pass without skips;
- `supported`: conformance plus maintained CI, distribution, diagnostics, and documented toolchain provisioning.

The Windows Go compiler host does not define Linux target layout. Proving the first target requires native Linux CI or a dedicated Linux runner, an explicit glibc baseline, a sysroot or runner image, Clang and GCC, and a target runtime bundle. WSL is not a project prerequisite.

The current Go prototype can emit deterministic C11 for a verified scalar, inert-struct,
flat-resource, and resource-tagged profile carrying this target identity. The inert-struct slice
includes nonempty source `@repr(C)` records whose fields may use `i8`, `i16`, `i32`, `i64`, `isize`,
`u8`, `u16`, `u32`, `u64`, `usize`, `f32`, `f64`, all
sixteen exact TargetSpec C scalars, admitted raw pointers, bounded integer, floating, C-scalar and
explicit C-enum arrays, target-admitted arrays of `@repr(C)` records, and acyclic nested `@repr(C)`
records. It preserves the public C tag and field names, emits dependencies
before their users, and emits target-
computed size, alignment, and offset assertions. Private `Option<i32>`, `Result<i32, i32>`,
all-`i32` resources, and resource-bearing tags remain compiler-private; resources are still
forbidden from `@repr(C)` and the public C ABI.
ADR 0137 keeps that ISO C11 spelling as the transport baseline and separates any future newer-mode
consumer validation from target ABI, runtime capability, and product emission identity.
A separate Linux/amd64 runner requires glibc, Clang, and GCC, links the embedded
scalar runtime, compares process status at low and optimized profiles, probes valid target layouts,
and runs each production unit under a closed ASan+UBSan mode. ADR 0214 records its first hosted
success, including bidirectional Clang/GCC ABI probes. The runner does not provide a public C ABI,
the complete product runtime, or the complete target profile. That narrow
capability does not advance the target itself to `emittable`.

Verbatim C names are admitted only after namespace-aware validation. File-scope `@repr(C)` tags and
external symbols reject every leading underscore; members reject double underscore and underscore
followed by uppercase while retaining `_lowercase`. All three surfaces reject C11 keywords,
generated-header macro names, the backend `FY_` macro prefix, and conflicting generated names.
Public record tags additionally reject the exact private tags `fy_region`, `fy_byte_slice`,
`fy_mut_byte_slice`, and `fy_str`. The closed target-specific `fy_std_` symbol allowlist and existing
public `fy_std_*` record tags remain admitted; neither prefix is opened generally.

## No native Fairy ABI

Stage 0 does not stabilize Fairy function mangling, ordinary Fairy calling conventions, `Option` or `Result` layout, resource layout, slice layout, drop symbols, or dynamic-library exports. Calls within one compilation are compiler-private.

Private inert structs may contain acyclic nested inert structs, including
`@repr(C)` structs, using target-computed size, alignment and offset assertions
and dependency-ordered C definitions. This does not make the containing private
type a C ABI type. A `@repr(C)` parent still requires every nested struct to have
`@repr(C)`; resource fields remain excluded from this inert-struct path.

The existing source declarations for C interoperation are:

```text
unsafe extern C fn
@repr(C)
@link_name
```

`pub` is not an ABI marker.

The opt-in static library has its own [C ABI v1](#c-static-library-abi-v1).

The current executable source subset implements `unsafe extern C fn` imports with an optional
single nonempty `@link_name("symbol")`, using
`i32`, `u8`, `u32`, `usize`, all sixteen distinct transport-only TargetSpec C scalars, raw pointers to
the previously admitted Fairy scalar set (`u8`, `i32`, `i64`, `u32`, `usize`) or opaque `void`, and raw pointers to an
admitted nonempty `@repr(C)` struct, plus the exact C-scalar pointer forms in ADR 0489 below. The
admitted nested output slots are exact `ptr mut ptr mut void` (`void **`) and
`ptr mut ptr mut c::T` (`<C T> **`) for an admitted C scalar; no other nesting is open. AST,
typed HIR, MIR, unsafe provenance, deterministic C
source/link identity, prototype emission, typed null, separate-object cross-compiler linking, and process-status
observation are wired. Source struct construction and field reads reach verified MIR, the MIR
interpreter for its executable scalar subset, and generated C. Inside an explicit unsafe boundary,
an exact `ref T -> ptr T`, `ref mut T -> ptr T`, or `ref mut T -> ptr mut T` cast may take the address of a direct
local place without inventing alias promises. The exact C-scalar pointees and the separate mutable
pointer-slot borrow are defined in ADR 0489. [ADR 0595](../adr/0595-unsafe-raw-integer-access.md) permits native dereference of named
Fairy integer pointers in unsafe code. [ADR 0596](../adr/0596-native-pointer-arithmetic.md) permits offsets,
distance and indexing on those pointers. [ADR 0597](../adr/0597-native-pointer-addresses.md) defines unsafe
address conversion via `usize` on 64-bit targets. [ADR 0598](../adr/0598-native-pointer-casts.md) permits
explicit `ptr_cast<T>` between Fairy integer and void pointers. [ADR 0599](../adr/0599-memory-intrinsics.md) defines native
byte operations on integer pointers. [ADR 0600](../adr/0600-unaligned-memory-and-endian-reads.md) adds fixed-size
unaligned scalar copies through byte pointers. [ADR 0601](../adr/0601-volatile-and-mmio.md) defines naturally
aligned volatile integer access and the compiler signal fence. Other pointer retyping,
mutability strengthening, safe-reference construction from a raw
pointer, and other raw-pointer casts remain unsupported. ADR 0286
adds only explicit `i32 <-> c::int` conversion when the selected target declares signed 32-bit
`c.int`; it does not add implicit promotion or broaden any other C-scalar conversion. The exact source-to-C
mapping is closed:

| Fairy C | TargetSpec key | C spelling | Provider |
| --- | --- | --- | --- |
| `c::bool` | `c.bool` | `_Bool` | C11 keyword |
| `c::char` | `c.char` | `char` | C11 keyword; signed on the selected target |
| `c::double` | `c.double` | `double` | C11 keyword |
| `c::float` | `c.float` | `float` | C11 keyword |
| `c::int` | `c.int` | `int` | C11 keyword |
| `c::long` | `c.long` | `long` | C11 keyword |
| `c::longlong` | `c.longlong` | `long long` | C11 keyword |
| `c::schar` | `c.schar` | `signed char` | C11 keyword |
| `c::short` | `c.short` | `short` | C11 keyword |
| `c::size_t` | `c.size_t` | `size_t` | `<stddef.h>`, ISO C11 |
| `c::ssize_t` | `c.ssize_t` | `ssize_t` | `<sys/types.h>`, POSIX.1-2008 |
| `c::uchar` | `c.uchar` | `unsigned char` | C11 keyword |
| `c::uint` | `c.uint` | `unsigned int` | C11 keyword |
| `c::ulong` | `c.ulong` | `unsigned long` | C11 keyword |
| `c::ulonglong` | `c.ulonglong` | `unsigned long long` | C11 keyword |
| `c::ushort` | `c.ushort` | `unsigned short` | C11 keyword |

Generated C asserts target-derived size and alignment for every used C scalar and signedness for
signed and unsigned integer families. Target-specific `c::ssize_t` also defines
`_POSIX_C_SOURCE 200809L`. Every C scalar supports foreign return to typed local to matching foreign
argument. Exact `c::int` additionally supports explicit bidirectional conversion with `i32` and
pure interpreter execution without a foreign call. C scalars otherwise have no source literal,
arithmetic, comparison, cast, or interpreter behavior. Exact C-scalar fields may appear directly or
through admitted nested `@repr(C)` records. Exact C-scalar pointers preserve the C-scalar identity
and target availability under ADR 0489; they are not converted to Fairy scalar pointers. This is not
implementation of public exports. Bounded callbacks have the separate admission below.
Integer-array, floating-array, explicit C-enum and record-array admissions are described below. By-value record
arguments are admitted only for the existing record shapes described below. The interpreter remains
fail-closed on every foreign call.

### Exact C-scalar raw pointers

[ADR 0489](../adr/0489-c-scalar-pointer-output-slots.md) admits exact
`ptr c::T -> const <C T> *` and `ptr mut c::T -> <C T> *` for each of the sixteen existing
`CScalarType` identities that the selected target supplies. Windows MSVC admits fifteen because it
has no `c::ssize_t`; `c::long` follows the selected LP64 or LLP64 target layout.
Representation-equal Fairy and C scalars remain distinct pointer targets.

The only nested pointer shape added is `ptr mut ptr mut c::T -> <C T> * *` for an admitted C
scalar. The existing exact `ptr mut ptr mut void -> void * *` output slot remains. Other
qualifiers, depth-three pointers, and nested pointers to records, arrays or Fairy scalars remain
closed.

Admitted values support typed null, pointer-value copy, internal and foreign arguments/results,
`@repr(C)` fields, and equality only between operands of the same exact pointer type. Existing
unsafe same-element `ref T -> ptr T`, `ref mut T -> ptr T` and `ref mut T -> ptr mut T` casts
apply to these C-scalar pointees for direct local places and borrowed C-scalar parameters. One
mutable slot borrow is added: `ref mut ptr mut c::T -> ptr mut ptr mut c::T`. Readonly nested
borrow variants remain closed.

At a foreign call, borrow and local-address casts lend existing storage only for the synchronous call. They do not
extend lifetime, transfer ownership, or guarantee retention; the C provider owns the validity
contract for any pointer it writes or returns. Dereferencing or moving C-scalar pointers, pointer
retyping, integer-pointer conversion, mutability strengthening, safe-reference construction from a
raw pointer, and new C-scalar literals or arithmetic remain closed.

Local Windows evidence is recorded in the [2026-11-01
receipt](../ops/windows-c-scalar-pointers-20261101.md): 15 portable and 16 POSIX emission targets,
four MSVC C11/C17 low/optimized executions and 45 cases per execution. Native Linux execution
remains deferred.

## C-representable types

Fieldless structs without `@repr(C)` use a private one-byte C11 transport with an
initialized dummy member. The member is not a Fairy field; constructors, value
copies, arguments, returns, nesting and plain-struct field replacement retain the nominal type. This representation
does not admit empty `@repr(C)` records or change the target layout engine's empty
aggregate rejection.

`@repr(C)` permits fixed-width integers, `c.*` scalars, `f32`, `f64`, raw pointers, fixed arrays, nested `@repr(C)` structs, and an explicitly based C enum. It rejects resources, safe borrows, slices, `str`, `CStr`, `Option`, `Result`, `Region`, `String`, `Buffer`, payload enums, empty structs, packed or custom alignment, unions, bit fields, long double, atomics, and vector types.

The implemented source/backend slice is deliberately smaller than that language contract: it
accepts only acyclic nonempty structs over `i8`, `i16`, `i32`, `i64`, `isize`, `u8`, `u16`, `u32`,
`u64`, `usize`, `f32`, `f64`, all sixteen exact TargetSpec
C scalars, admitted raw pointers including opaque `void` and exact C-scalar pointers, bounded
integer, floating and C-scalar arrays, and
nested structs that are themselves `@repr(C)`. C-scalar fields use the same exact transport table and provider
assertions as foreign scalar signatures. One flat record crosses the real SystemHeap C unit; one nested record crosses
the real Buffer C unit; exact self-linked node, Arena, and Region records cross the real Arena C
unit. The Arena crossing requires that the selected provider's `uint64_t` is exactly
`unsigned long` before using `c::ulong` for the generation fields. Other contracted field families
remain fail-closed until their source typing, layout,
ABI, and native crossing tests are connected together.

[ADR 0477](../adr/0477-repr-c-integer-array-fields.md) admits array fields with `u8`, `i32`, `i64`,
`u32` or `usize` elements and lengths `1..=4096`. [ADR 0482](../adr/0482-repr-c-integer-array-transport.md)
adds `i8`, `i16`, `u16`, `u64` and `isize` elements, using `int8_t`, `int16_t`, `uint16_t`,
`uint64_t` and `intptr_t` C element types. Together these are the ten Fairy integer families; each
uses actual C array members with target-derived layout assertions.

ADR 0477 arrays retain construction, whole-field reads, whole-field and nested replacement, and
record argument/result copy value semantics. Their raw-field references, views, element stores and
iteration remain closed; read indexing copies the field first. Bare foreign array parameters/results
remain closed for both admissions.

For the ADR 0482 families, C-produced values support whole-field reads, inferred and typed array
locals, internal by-value array arguments/results, record copies, explicit reconstruction and direct
whole-field replacement through a mutable record or record reference. Nested record reads and copies
are allowed. The `IntegerTransportArray` source helper distinguishes these fields from ordinary
executable arrays. Element literals, indexing, stores, views and iteration, scalar operations and
casts, private structs with these direct arrays, bare foreign array parameters/results, new scalar
pointers and direct arrays in resource, enum or tagged payloads remain outside executable admission.
New nested field-store paths are also excluded. ADR 0480's scalar restrictions remain unchanged.

[ADR 0483](../adr/0483-repr-c-floating-array-transport.md) extends those whole-field rules to
`f32` and `f64` arrays of lengths `1..=4096`, using actual `float[]` and `double[]` C members. The
`TransportOnlyArray` helper covers these fields together with the existing `IntegerTransportArray`
families. Inferred and typed locals, internal value arguments/results, nested record reads and
copies, reconstruction and direct referenced replacement are admitted. Floating literals,
arithmetic, comparisons, casts, indexing, element stores, iteration and views; bare foreign arrays;
pointer elements or pointer-based array transport; direct private arrays;
resource, enum, `Option` or `Result` payload arrays remain closed. Record-element arrays have the
separate admission in ADR 0488 below.

[ADR 0484](../adr/0484-repr-c-scalar-array-transport.md) extends the same bounded whole-array
transport to all sixteen exact `c::*` identities when the selected target supplies them.
`c::long` arrays follow target LP64/LLP64 layout; `c::ssize_t` remains POSIX-only. C `_Bool` arrays
do not admit Fairy `bool` arrays. C/Fairy arrays remain distinct even when their representations
match, and scalar conversions do not convert arrays. Existing wrappers and element copies carry
the values without additional runtime code or cache formats. Local source/MIR/interface checks,
both target emission profiles and all four MSVC C11/C17 low/optimized native crossings pass.
Native Linux execution for this addition remains pending.

The shared native record probe checks ADR 0477 array layout, all elements and copy isolation. Local
MSVC execution is recorded in the [F2-1 update](../development/phase2-target-scope.md#f2-1-integer-array-fields);
hosted Linux evidence passed in the [F1-F3 receipt](../development/phase2-target-scope.md#hosted-f1f3-receipt-2026-10-23).

The ADR 0482 implementation and native proof at `af181d65` use
[`integer_arrays.go`](../../internal/foreignstructprobe/integer_arrays.go) to check independent C
observation of every element, array value arguments/results, borrowed nested reads and whole-field
replacement. Focused compiler and backend checks pass, and MSVC 14.51.36231 passes all four
C11/C17 low/optimized executions with expected 42 and empty output. The [previous hosted F2-5
receipt](../development/phase2-target-scope.md#hosted-f2-5-receipt-2026-10-23) at `f79e55c6` passed
all nine jobs in [Frontend run 39849506646](https://github.com/0disoft/fairyc/actions/runs/39849506646)
and remains historical for F2-6. The historical `82b760cb` F1-F3 receipt remains historical and
does not cover this expansion.

ADR 0483 source, emission and focused tests are committed at `36dc9dcc`; its expanded shared probe
is committed at `2199a87d`. Local compiler, package and shared-emission checks pass, and local
Windows MSVC passes C11/C17 low/optimized with all four executions. Those local results are
historical pre-push validation. The [hosted F2-6
receipt](../development/phase2-target-scope.md#hosted-f2-6-receipt-2026-10-23) at `9e1500e1` covers
Linux native and hosted execution. The previous `f79e55c6` hosted F2-5 receipt is historical for
this slice.

The Windows target product smoke uses a separate private `usize` generation transport. Under the
selected x64 MSVC TargetSpec, `usize` and the C unit's `uint64_t` are both eight-byte, eight-aligned
unsigned storage. That private same-layout crossing is sufficient for the closed initialization,
begin, allocation, reset, and drop calls, but it does not alias the types in the language, stabilize
the Arena representation, or admit arbitrary cross-translation-unit aggregate transport. The
Windows FY caller observes state and pointer transitions without dereferencing allocated bytes.

The same Windows product smoke now carries private 16-byte text and CStr views, 32-byte nested
String/CString records, and an 8-byte two-`u32` owned-text result. It executes small aggregate return
transport from the separately compiled C unit for String and CString operations at both profiles.
That is one closed same-toolchain source crossing, not a stable record ABI, broad aggregate-return
conformance, or byte-content proof. ADR 0476 separately admits by-value record parameters below.

The safe owned-text example and ADR 0247's public SDK wrapper use a separate opaque storage bridge
rather than passing those records as public Fairy types. C loads and stores the private record bytes
with `memcpy`; the bridge proves the current implementation-private layout crossing but does not
assign a C effective type to generated resource storage or stabilize that storage as ABI.

The implemented foreign-result slice admits those same nonempty acyclic `@repr(C)` records by value.
Generated C emits the exact public struct return type and ordinary assignment. A generated Fairy
caller is configured to receive both an 8-byte INTEGER-class result and a 20-byte MEMORY-class
hidden result from a separately compiled C callee in both compiler directions and profiles.
[ADR 0476](../adr/0476-repr-c-struct-foreign-arguments.md) additionally admits those same record
shapes as foreign arguments. The generated prototype and call retain the exact public struct type;
the C compiler handles register and stack transport without flattening or pointer substitution.
The shared source fixture checks small and large argument/result copies, unchanged caller values,
and a nested record with a `c::double` field after six integer arguments. The existing native lanes
compile caller and callee separately. The [current hosted F2-6
receipt](../development/phase2-target-scope.md#hosted-f2-6-receipt-2026-10-23) covers these argument
observations in both compiler directions and profiles; the previous F2-5 receipt remains historical
for this expansion, and prior struct-result receipts attest results only historically. Other
aggregate parameter families remain closed.

C enums specify their underlying `c.*` integer. The backend may transport them as a fixed integer type plus constants rather than relying on a host compiler's default enum size.

[ADR 0479](../adr/0479-repr-c-floating-field-transport.md) admits distinct Fairy `f32`/`f64`
transport in repr(C) fields, including nested repr(C) records. C-produced records supply exact
floating values for local copies, internal value arguments/results, explicit record construction
and foreign record argument/results. C storage uses `float`/`double` with target-derived
size/alignment assertions plus binary32/binary64 precision and exponent checks. The source types
remain distinct from `c::float`/`c::double`. Floating literals, arithmetic, comparisons, casts,
array element operations and views, tagged/resource payloads, direct floating-field stores, private
direct floating fields and standalone foreign floating signatures remain closed. The pure interpreter rejects
foreign calls. The shared native record probe observes finite values, signed zero, infinities,
quiet NaNs and subnormals; it does not promise signaling NaN behavior or NaN payload identity.
The [F2-3 update](../development/phase2-target-scope.md#f2-3-floating-field-transport) records the
local checks; the [current hosted F2-6
receipt](../development/phase2-target-scope.md#hosted-f2-6-receipt-2026-10-23) covers the hosted
compiler/profile combinations.

[ADR 0480](../adr/0480-repr-c-integer-field-transport.md) adds distinct Fairy `i8`, `i16`, `u16`,
`u64` and `isize` field transport using `int8_t`, `int16_t`, `uint16_t`, `uint64_t` and `intptr_t`.
C-produced values support typed locals, internal value calls, record copies, explicit reconstruction
and foreign record arguments/results, including nested repr(C) records. Generated assertions check
the target size, alignment and signedness. `isize` follows target pointer width rather than C `long`.
Literals, operators, comparisons, casts, arrays/views, direct scalar-field stores, direct private
fields, scalar resource/tagged/enum payloads, bare foreign signatures and pointers to these new
scalar families remain closed. These restrictions do not remove existing nested-record operations.
The shared probe observes signed minima/maxima, unsigned maxima, zero and ordinary values and
checks caller-copy isolation. See the [F2-4 update](../development/phase2-target-scope.md#f2-4-remaining-integer-field-transport)
for the local checks; the [current hosted F2-6
receipt](../development/phase2-target-scope.md#hosted-f2-6-receipt-2026-10-23) covers their hosted
Linux execution.

[ADR 0478](../adr/0478-explicit-c-enum-fields.md) implements payload-free enums with an explicit
`@repr(c::integer)` base. Variants use zero-based declaration ordinals within the base's admitted
range. The enum retains its nominal type in Fairy; its C storage is a typedef of the exact selected
integer scalar with target size/alignment and provider assertions. Such enums may be fields of
repr(C) records, including nested records, and cross foreign calls inside record arguments/results.
Direct enum-field replacement preserves exact nominal typing and copy isolation. A switch traps on
an undeclared foreign ordinal rather than assuming it is valid. Plain private enums, payloads,
explicit discriminant values, enum-field borrows, nested enum leaf replacement and
standalone foreign enum arguments/results remain outside this admission. Target availability still
applies, including the absence of `c::ssize_t` on Windows. The
[F2-2 update](../development/phase2-target-scope.md#f2-2-explicit-c-enum-fields) records local native
execution; the [current hosted F2-6
receipt](../development/phase2-target-scope.md#hosted-f2-6-receipt-2026-10-23) covers hosted Linux.

[ADR 0485](../adr/0485-repr-c-enum-array-transport.md) admits bounded `1..=4096` element arrays of
these explicit enums as repr(C) fields. Whole-value transport preserves nominal identity and exact
integer representation, including undeclared foreign ordinals. Typed/inferred locals, internal
array arguments/results, reconstruction, nested record reads/copies and direct whole-field
replacement follow the existing transport-only array rules. Array literals, indexing, length,
views/iteration, field borrowing, nested field stores, bare foreign arrays and direct private/
resource/tagged payload arrays remain closed. Local source/MIR/interface and both target-emission
checks pass; MSVC C11/C17 low/optimized native execution passes. Native Linux proof is pending.

[ADR 0488](../adr/0488-repr-c-record-array-transport.md) adds `Element[N]` fields where both the
containing record and `Element` are actual acyclic nonempty `@repr(C)` records and `N` is in
`1..=4096`. Elements may use the existing ABI leaves, nested `@repr(C)` records, admitted bounded
integer, floating, exact C-scalar and explicit C-enum arrays, or further record-array fields.
Direct array-of-array element types, empty or cyclic records, and pointer forms outside the
separate ADR 0489 C-scalar subset remain closed. Target layout and the existing pointer-target
checks apply recursively.

The C member is an actual generated C structure array, such as `Element field[3]`, not a pointer or
private transport structure. Whole C-produced field reads, inferred and typed locals, internal
by-value array arguments/results, record copies and reconstruction, direct whole-field replacement
through a mutable record or record reference, and nested record reads/copies are admitted. Private
assignable wrappers copy each C structure element by assignment; raw storage is not reinterpreted
as a wrapper and transport does not rely on `memcpy` reinterpretation. Nominal element identity,
fields and length cross HIR, MIR, the MIR codec, public interfaces and cache identity.

Plain-scalar-field record arrays retain their existing literals, indexing, length, views and
iteration. Newly admitted nonplain elements are transport-only: element literals, indexing, length,
stores, views/iteration and other element operations remain closed, with source checks and forged
MIR checks enforcing the boundary. Bare foreign arrays, new direct private/resource/tagged arrays
of these nonplain record elements, and nested stores for the new shape remain closed. Existing
integer, floating, exact C-scalar and C-enum array admissions are unchanged. ADR 0488 changes no
format, opcode, runtime, grammar, dependency, SDK, CLI or CI surface. The
[Windows receipt](../ops/windows-record-array-transport-20261101.md) records the final evidence:
the full foreign-struct package passes with 133 portable/139 POSIX shapes and 428/448 generated
functions, skipping only the Linux-native test. Four MSVC 14.51.36231 C11/C17 low/optimized
forward executions each run 12 record-array cases, including length 4,096; four reverse executions
each carry 133 records x 3 value sets through separate caller/callee objects. The C bridge enters
generated Fairy bodies, and two assertion-trap executions pass with status 134, control byte 6 and
empty streams. Full tests pass for the seven HIR, semantic, MIR, MIR-codec, module-interface,
package-artifact and C-backend packages; compiler coverage is limited to its record-array/aggregate
filter. Scoped `go vet` passes. Native Linux execution remains deferred.

By-value `@repr(C)` struct arguments and returns are included. The target layout engine must agree with the C compiler's actual ABI classification.

### Windows aggregate crossings, 2026-11-01

Code `d558eb1f` adds the shared [bidirectional aggregate probe](../../internal/foreignstructprobe/bidirectional.go)
and its [execution tests](../../internal/foreignstructprobe/bidirectional_test.go). The matrix
contains 116 portable record shapes: existing small/large and nested records, all ten Fairy
integer field families, Fairy/C floating fields, all fifteen Windows C scalar field families,
integer/floating/C-scalar/explicit-enum arrays, raw-pointer fields and a 4096-element array.
Each record uses three independent C-produced value sets with field/element variation. Pointer
targets have static C lifetime; only identity and copy transport are checked, not dereference or
ownership transfer. Existing forward probes retain their copy-isolation observations.

Local MSVC 14.51.36231 passes C11/C17 low/optimized: four native executions with expected
status 42 and empty streams. Each run links two independently compiled objects and checks
their receipts plus the final PE and unwind structures. A C observer calls a test-only bridge
to the actual generated Fairy reconstruction function and checks every returned leaf field and
array element. A marker confirms the Fairy body ran. Two additional low/optimized executions
force an assertion inside that C-to-Fairy path and observe status 134 and trap-channel category 6.

The bridge is appended by the fixture using emitted function metadata; generated definitions
and linkage are preserved. It is not a source export, an aggregate callback admission, or an
independent-compiler/register oracle. The ordinary callback signature and public export limits
below remain unchanged. The baseline checks reject empty records, Fairy `bool` fields, safe-borrow
and owning-tag fields and bare foreign array results. They predate ADR 0488's separate
record-element-array admission; that slice has independent Windows native evidence in the ADR.
This work fixes the backend's accidental conversion of a repr(C) Fairy `bool` field to private integer storage
before admission; use exact `c::bool` for the supported C field.

Both target emission checks pass locally. The POSIX matrix has 122 shapes, adding `ssize_t`
array/enum-array families and the direct C scalar field. Native Linux execution is deferred
by maintainer request, along with the GNU companion checks, to the [batched validation queue](../development/ordered-work-20261031.md#batched-native-linux-validation-2026-11-01).
See the [bounded Windows receipt](../ops/windows-aggregate-crossings-20261101.md) for commands,
scope and omissions. No target maturity flag or public ABI support claim is promoted.

## Functions and callbacks

C variadics are rejected and require a fixed-signature shim.

The experimental C++23 application emitter admits direct calls to explicit
`unsafe extern C fn` declarations on Windows MSVC and Linux GNU x86-64.
Its C boundary uses the standalone fixed-width import types `u8`, `i32`,
`u32`, and `i64` for every parameter and the result. Zero-argument
declarations are allowed. The emitter uses the exact verified C link name
and a single `extern "C"` prototype for compatible aliases. The caller
uses the usual Fairy `unsafe` scope, and the C implementation must return
normally across the boundary. Supply the companion C object or library
when linking the generated application.

The only Stage 0 callback form is non-capturing, synchronous, same-thread, call-bounded `unsafe extern C fn` with explicit user data. Nullable, retained, asynchronous, cross-thread, and exception- or `longjmp`-crossing callbacks remain unsafe raw integrations.

[ADR 0481](../adr/0481-bounded-c-callbacks.md) implements the first bounded source signature:

```fairy
unsafe extern C fn i32 visit(
    i32 value, unsafe extern C fn i32(i32, ptr mut void) callback, ptr mut void data);
unsafe fn i32 handle(i32 value, ptr mut void data) { return value + 1; }
fn i32 main() { return unsafe { visit(41, handle, null) }; }
```

[ADR 0490](../adr/0490-ordinary-synchronous-callbacks.md) extends that signature to
zero through eight scalar/raw-pointer value parameters plus a final user-data pointer,
with scalar/raw-pointer or `void` result. Values include the existing Fairy integer and
floating transport types and target-available exact `c::*` identities. Pointer depth,
pointees and qualifiers remain the closed set defined in ADR 0490; by-value records,
arrays, enums and resources are not callback values. Standalone foreign declarations
for the newer Fairy scalar types remain unchanged.

The callback is the penultimate import parameter. The final user-data pointer must
exactly match its last parameter, including pointee and mutability. The argument names
a non-capturing unsafe Fairy function with the exact signature and no declared effects.
An internal C adapter supplies the C function-pointer ABI; it creates no public export.
Pointer size/alignment are checked against TargetSpec. Null user data is allowed when
unused; the callback cannot be null. Callback locals/fields/arrays/results, casts and
indirect calls remain closed. The original signature and typedef remain compatible.

The unsafe import promises same-thread synchronous invocation before returning and no retention
of the callback or call-bounded data. C must not unwind or `longjmp` across Fairy frames. The
compiler verifies the source signature, direct argument placement and nonescaping MIR temporary;
it cannot prove a C implementation honors those promises. Raw user-data validity remains the
caller's responsibility, with existing borrow-to-pointer checks retained. The pure interpreter
rejects this integration. The [F3 update](../development/phase2-target-scope.md#f3-bounded-c-callbacks)
records the local checks; the [current hosted F2-6
receipt](../development/phase2-target-scope.md#hosted-f2-6-receipt-2026-10-23) covers hosted execution of the original signature only. Ordinary callback Windows evidence is
[recorded separately](../ops/windows-ordinary-callbacks-20261101.md); its Linux execution is deferred.

Fairy source TLS, C TLS symbol import or export, C++ ABI, and foreign unwinding are excluded.

## C static library ABI v1

The Linux AMD64 [shared library preview](linux-amd64-shared-preview.md)
reuses the v1 C signatures with an explicit shared bundle option.

On x86-64 Linux GNU and x86-64 Windows MSVC, an explicit export maps a root-package
Fairy function to a unique ASCII C symbol starting with `fairy_`. Exported arguments
and results use `i8/i16/i32/i64` or `u8/u16/u32/u64`, spelled as the corresponding
`<stdint.h>` types. The generated declarations define the C interface. Callers
compile the header independently and link the archive for the same target.

The archive contains the selected functions and their reachable private scalar
helpers. The admitted functions use scalar control flow and calls within the
compilation. A reachable trap, effect, external call, resource, pointer or borrow
cannot be exported. Internal function names have static linkage. The library
requires no Fairy runtime initialization and defines no executable entry point.

### Opt-in record exports

`build-lib --abi-records` also accepts nonempty, flat `@repr(C)` records
as by-value parameters and return values. Each field must be one of the
eight fixed-width integer types listed above. The interface uses the source
record tag and field names in declaration order. The generated C11 header
asserts the default target size, alignment and offset of every field. Compile
the caller with the archive's target ABI and default record packing.

The type rules apply to reachable helpers too. Record construction and
field reads join the admitted operations. Plain structs, nested records,
arrays, pointers, borrows, machine-width integers, floating-point fields,
resources and callbacks fall outside this option. A failed export leaves
the requested ZIP unpublished. Existing scalar-only headers, symbols and
bundle member names retain their ABI v1 format.

Record layout or field order changes require rebuilding the archive and
caller together. The [C record library example](../../examples/c_record_library/README.md)
links a C11 caller independently and exercises 8-, 16- and 24-byte records
and signed and unsigned boundary values.

### Opt-in nested record exports (ABI v2)

`fairyc build-lib --abi-nested-records` enables ABI v2 for by-value
exports. A record must be nonempty and use `@repr(C)`. Its fields must
be fixed-width integers or records that follow the same rules. A flat
record has depth one, and nesting is limited to eight levels.

The header defines every required record in dependency order and includes
size, alignment and offset assertions for each. The
[nested record example](../../examples/c_nested_record_library/)
shows parameter and return values exercised by an independent C caller
on x86-64 Linux and x64 Windows. The default and `--abi-records` continue
to emit ABI v1.

### Opt-in byte array record exports (ABI v3)

`fairyc build-lib --abi-byte-arrays` selects ABI v3. It accepts the ABI v2
record fields and fixed `u8[N]` members with `1 <= N <= 4096`. The header
declares each byte array as a `uint8_t` C array and checks the containing
record's size, alignment and offsets. Callers pass and return the enclosing
record by value. Bare array parameters and results, arrays with other element
types, and the other exclusions of ABI v2 remain outside this contract.
The [byte array library example](../../examples/c_byte_array_library/) uses
both a small identifier and a larger digest through an independent C caller.

### Opt-in fixed integer array record exports (ABI v4)

`fairyc build-lib --abi-integer-arrays` selects ABI v4. It admits the ABI v3
record fields and fixed `u16[N]` and `i32[N]` fields for `1 <= N <= 4096`,
including fields inside nested `@repr(C)` records. The generated C header
uses `uint16_t` and `int32_t` arrays with target-specific size, alignment and
offset assertions. Pass and return the enclosing records by value.

ABI v4 keeps the existing language operations for these array types.
`u16[N]` supports whole-array transport in the admitted source subset.
Bare exported arrays and other element types remain outside the C export
contract. The [integer array library example](../../examples/c_integer_array_library/)
exercises small, medium and nested by-value records from independent C11 and
C17 callers. The ABI report records every array length and `abi-diff` flags
length changes as breaking.

### CMake consumer bundle

For Linux AMD64 `--shared --cmake`, see the
[shared library import](linux-amd64-shared-preview.md#cmake-consumer).
The following archive contract applies to static builds.

Add `--cmake` to `fairyc build-lib` to include `FairyCConfig.cmake` and
`fairyc_library.json` next to the public header and static archive. The
JSON schema is `fairyc.cmake-library-bundle/v1`. It records the target,
the ABI identifier (`fairyc.c-static-library-abi/v1` through `/v4`), relative header and
archive names, sorted C symbols, and whether the header exports records.

Extract the ZIP together in any directory. An independent CMake project
can locate it through `FairyC_DIR` and link `FairyC::Exports`.

```cmake
cmake_minimum_required(VERSION 3.25)
project(consumer LANGUAGES C)
find_package(FairyC CONFIG REQUIRED)
add_executable(consumer consumer.c)
target_link_libraries(consumer PRIVATE FairyC::Exports)
if(MSVC)
  set_property(TARGET consumer PROPERTY MSVC_RUNTIME_LIBRARY MultiThreaded)
endif()
```

```sh
cmake -S . -B build -DFairyC_DIR="/path/to/extracted bundle"
cmake --build build --config Release
```

The import uses bundle-relative paths and checks the configured C toolchain
at configure time. Supported consumers are x64 Windows MSVC and x86-64
Linux with glibc and GCC or Clang. For Windows, use the x64 generator target
and the static MSVC C runtime (`/MT`), including when the consumer has debug
information. CMake is a consumer dependency. Building the ZIP uses the
ordinary Fairy C native toolchain.
The [Linux ARM64 preview](linux-arm64-preview.md#static-libraries-for-cmake-and-c23)
provides the same CMake import for the opt-in C ABI v1 subset.

Use `--cmake --bundle-name telemetry` to link several Fairy C libraries
into one C program. Names contain 1–32 lowercase ASCII letters or digits
and start with a letter. This bundle contains `FairyC_telemetryConfig.cmake`,
`fairyc_telemetry_exports.h`, `fairyc_telemetry_library.json`, and
`fairyc_telemetry_exports.lib` or `libfairyc_telemetry_exports.a`.
Load it with `find_package(FairyC_telemetry CONFIG REQUIRED)` and link
`FairyC_telemetry::Exports`. Exported record tags use the
`fairyc_telemetry_` prefix, including tags in nested fields. Their
field layout and the C symbols specified through `--export` stay the
same. Give each bundle a distinct name and each export a distinct C
symbol when linking them into one program.

### C++23 consumers

Use `fairyc build-lib --cxx23` with any admitted C static-library ABI mode.
The generated `.h` keeps the C symbols, field names, and layout. It declares
the functions with C linkage and checks record layout using C++ assertions
when included from C++. The compiler reports incompatible exported symbols,
record tags, and field names before publishing the ZIP.

Add `--cmake` to use the same imported target in a `project(consumer LANGUAGES
CXX)` project with a `consumer.cpp` source. The import probes the C++ target,
checks that the bundled header and archive compile and link, and requests
`cxx_std_23`. A project with both C and C++ enabled can use the same header
and archive. Use x64 MSVC with `/MT` on Windows or x86-64 glibc with GCC or
Clang on Linux, with a compiler that supports C++23. Without CMake, include
the header and link the archive directly using the same native target and CRT.
The Linux ARM64 preview also accepts `--cxx23` for its C ABI v1 subset.

The bundle contains a native archive compiled as C11 and retains its C ABI
version. `--verify-bundle` continues to validate that C interface and archive.

### Public C interface report

`fairyc build-lib --abi-report` adds `fairyc_abi.json` to the ZIP. A
named bundle instead adds `fairyc_<name>_abi.json`. The report uses the
`fairyc.c-library-interface/v1` schema. It records the target, ABI version,
C symbols and their ordered parameter and result types, and the transitive
public record definitions. Each record includes its C tag, size and alignment.
Fields appear in declaration order with their C type, byte offset and array
length, where applicable. The existing CMake metadata v1 stays available
with the same fields.

Compare two extracted reports for the same target in baseline-to-candidate order.

```sh
fairyc abi-diff previous/fairyc_abi.json candidate/fairyc_abi.json
```

Private implementation changes leave the report unchanged. Adding public
functions and their record definitions is compatible. Removing or changing a
signature, changing a public record's definition, or changing the selected
ABI version yields exit 1. The check compares C declarations and layouts.
Behavioral compatibility still requires consumer tests.

### Verified C bundle

`fairyc build-lib --verify-bundle` includes the public ABI report and
`fairyc_verification.json`. Named bundles use
`fairyc_<name>_verification.json`. The compiler checks declarations, field
types, size, alignment and offsets against the report with the selected
native C compiler. It also checks that the compiled target object is in the
final static archive and that its public function definitions and archive
index agree with the requested `fairy_` exports. Verification finishes
before the ZIP is published.

The [`fairyc.c-library-verification/v1` receipt](../../spec/cli/c-library-verification-v1.schema.json)
records `target`, `abi`, and
sorted `symbols`. Each of `header`, `archive`, and `abiReport` records the
ZIP-relative `path` and lowercase `sha256` of the exact member bytes.
Run `fairyc verify-library build/library.zip` before extraction. It checks
the receipt, member hashes, ABI report and public `fairy_` definitions and
index in AMD64 COFF and AMD64 or ARM64 ELF archives. These checks work across
host platforms. With optional CMake files it checks the metadata against
the interface and reads the CMake script as opaque data. The header has a
32 MiB limit, the archive 64 MiB, and each receipt, report and optional CMake
file 4 MiB.

Pass `--expected-sha256 <hex>` using a SHA-256 delivered through a trusted
channel to bind all ZIP bytes, including the optional CMake files. Receipt
verification alone establishes internal consistency. Build-time C header
and layout assertions are performed by the producer's native compiler.

## Startup, linking, and debugging

The C compiler driver owns compilation, CRT startup objects, default libraries, and linking. The generated program uses a small C entry shim that calls Fairy source `fn i32 main()`. Stage 0 does not directly invoke `ld`, `lld`, or a native object writer.

The native differential lane's `drop-trace-v0` observer and four-byte stderr records are
conformance instrumentation, not a Fairy ABI, C ABI, runtime ABI, source-visible hook, or product
artifact contract. Product C emission and product builds do not declare or link the observer.

Debugging is delegated to generated-C `#line` directives and the C toolchain's DWARF output. Accurate Fairy local-variable and ownership-state debugging is not promised.

## `TargetSpec`

Semantic target data includes target identity, architecture, OS and environment, endianness,
pointer and function-pointer layouts, scalar layouts, `usize` and `isize`, C scalar layouts,
signedness, optional typedef header/availability providers, natural alignment, aggregate layout and
C ABI classifier identities, stack and return rules, object format, symbol rules, unwind model,
debug contract level, and supported `@repr(C)` features. Language scalars cannot name C providers;
provider-qualified C typedefs must name both a header and a closed availability profile.

It contains no local executable or SDK paths.

`internal/target` now implements host-independent descriptions under `fairyc.target-spec/v0`.
For `x86_64-linux-gnu` it fixes little-endian LP64, eight-byte pointers and
function pointers, the Stage 0 language and permitted C scalar size/alignment table, 16-byte SysV
call alignment, the 128-byte red zone, zero shadow space, SysV AMD64 aggregate and return-classifier identities,
ELF64 symbols, DWARF CFI unwind, generated-C DWARF debugging, and the permitted `@repr(C)` feature
vocabulary. The scalar tables are ordered by canonical type name and every alignment is validated
as a nonzero power of two.

For `x86_64-windows-msvc` it fixes little-endian LLP64, eight-byte pointers and function pointers,
four-byte C `long`, eight-byte `size_t`, no POSIX `ssize_t`, 16-byte call alignment, zero red-zone
bytes, 32 shadow-space bytes, Microsoft x64 aggregate and return identities, COFF objects and
symbols, `.pdata`/`.xdata` unwind metadata, and generated-C CodeView/PDB debugging. Its target
profile assumes MSVC's default signed plain `char` and therefore excludes `/J`.

The shared layout engine now executes a separate nine-case Windows repository manifest. It proves
LLP64-sensitive leaf layouts, rejects POSIX `ssize_t`, and computes one exact 32-byte mixed record
with eight-byte aggregate alignment and explicit internal/trailing padding. Its eight pass cases
now generate a private C11 unit with `sizeof`, `_Alignof`, field-size, and `offsetof` assertions.
The configured Windows host smoke compiles and executes that unit with local x64 MSVC at low and
optimized profiles. This is direct local layout evidence for those eight cases, not a hosted
receipt, complete scalar table, call/return, object, or unwind observation.

These entries define target facts. Every listed C scalar now has exact source transport, but the
entries do not claim C-scalar value semantics, aggregate forms, or additional call classes in the
current semantic frontend or C backend.

`internal/layout` now executes those facts for scalars, pointers, explicitly based C enums,
positive fixed arrays, and nonempty nested structs. Its versioned v0 manifest records exact size,
natural alignment, declaration-order field offsets, top-level internal padding, tail padding, and
closed rejection codes across 16 cases. This proves the internal target-layout algorithm against
repository expectations only. The eleven valid cases now also generate a private recursive C11
plus POSIX typedef probe
with `sizeof`, `_Alignof`, field `sizeof`, and `offsetof` assertions configured for four
Clang/GCC low/optimized executions. Those executions are not yet observed on a hosted Linux runner;
call, return, object, and bidirectional ABI probes remain required native evidence.

`internal/cabi` now executes the closed Stage 0 SysV AMD64 classification model over those same
target-laid-out types. It assigns `INTEGER`, `SSE`, or `MEMORY` eightbyte classes; maps fixed
arguments to the six integer and eight SSE argument registers; maps returns to the two integer and
two SSE return registers; rolls an aggregate wholly to the stack when either register family is
insufficient; and reserves `rdi`/returns `rax` for a hidden memory-result pointer. The versioned v0
C ABI manifest records 17 exact cases, of which 14 pass cases feed the native probe. The Linux
    runner now generates separate caller and callee objects for those pass cases,
crosses Clang-to-GCC and GCC-to-Clang at low and optimized profiles, and plans 56 zero-output
executions. That configured cross-compiler path is not an observed hosted receipt or Fairy source
aggregate FFI lowering, does not expose exact stack-area offsets, and does not clear the
`bidirectional-c-abi-fixtures` target marker.

For `x86_64-windows-msvc`, the same engine selects a separate Microsoft x64 algorithm. Four
declaration-order parameter slots choose RCX/RDX/R8/R9 for integer, pointer, small-record, or
by-reference-pointer transport and XMM0-3 for scalar floating transport. Later parameters use the
stack. Naturally laid out records of exactly 1, 2, 4, or 8 bytes travel as integer values;
odd-sized and larger records travel indirectly. A memory result uses a hidden pointer in RCX,
returns that pointer in RAX, and moves the first explicit parameter to slot one. The separate
Windows v0 manifest executes 15 exact cases, of which 12 are pass plans. These facts clear only the
missing classifier capability. The twelve pass plans additionally generate separate caller and
callee C11 translation units; local x64 MSVC compiles, links, and executes the pair at low and
optimized profiles. That proves value transport across a same-version MSVC boundary for this
closed subset only. It does not prove source-level Fairy lowering, an independent compiler or
register-level oracle, exact stack/shadow-store placement, complete PE/COFF object or unwind
metadata, or hosted evidence.

A separate shared generated-Fairy probe does cover one source-level result boundary. The Windows
backend emits its `@repr(C)` 8-byte two-`u32` and 20-byte five-`u32` foreign results, then local x64
MSVC compiles that caller and a hand-written C callee as separate objects at low and optimized
profiles. The identical C11 units repeat under explicit C11 and C17 consumer identities. All four
executions return 42, and every object, linked image, and unwind structure passes the bounded
inspectors. This proves the same-MSVC source-to-C return path and focused C17 consumer compatibility
for those two shapes only; it
does not provide an independent compiler or register oracle, aggregate parameters, callbacks,
exports, nested results, or hosted evidence.

The Windows smoke additionally parses all fifty-nine linked target or probe executable images without
invoking the host loader as the parser. The target-neutral product, both declared-target profile
products, thirteen package-workspace build products including safe `std::io`, `std::bytes`, and
`std::text` products, nine package-workspace run products, both safe FY
File lifecycle products, both safe FY owned-text lifecycle products, two direct run-target temporary
products, two exec-target temporary output products, both profiles of the raw Windows File, raw Buffer, raw owned-text, raw Arena, layout, ABI, REL32-link, generated-Fairy
struct-result, and unwind probes, plus four archive/COMDAT input-order variants must be
bounded AMD64 PE32+ large-address-aware non-DLL console images with aligned headers and sections, a
readable executable `.text` section, and an entry point inside executable code. Import payloads are
not interpreted. The exception directory, `.pdata`, and referenced unwind records separately cross
the bounded Microsoft x64 structural inspector; language-specific handler data, recursive chain
equivalence, and chained-tail relocations remain unproven. ADR 0240 proves one profile-specific
handler-tail relocation. This is executable-image and
bounded unwind-structure evidence only, not complete COFF symbol/relocation, CodeView/PDB, or
distribution conformance.

The [2026-11-01 generated-object receipt](../ops/windows-coff-relocations-20261101.md), code
`07fd28a9`, adds final-link evidence over five actual SDK workspaces and both ordinary Windows
profiles: twenty `unit.obj`/`runtime.obj` inputs and ten native executions. The observed families
are REL32 and ADDR32NB. All 2,404 retained fields match independently recomputed target/addend/site
formulas and final PE bytes; 729 discarded fields have exact COMDAT selection/log evidence.
The checker records object section indices, symbol targets and linked RVAs and rejects missing
ownership, unknown relocation kinds, overlapping fields and final-byte disagreement. Its bound
is 65,536 relocation fields per object. It captures map/log evidence without adding debug,
no-ICF or other nonproduction compilation flags. This is a measured SDK corpus, not an exhaustive
claim over all programs, compiler CLI objects or CRT archive members. ADDR64, REL32 variants,
SECTION and SECREL are not newly observed live-object evidence here; their existing separate
probes retain their original limits. Linux execution remains deferred.

Before returning any linked Windows artifact, the shared C driver now parses every intermediate
MSVC `.obj` as raw AMD64 COFF. It rejects optional PE headers and linked-image flags; requires
bounded raw and relocation ranges, readable executable `.text` or `.text$...` code, valid primary
relocation symbols and AMD64 types, exact COMDAT section definitions, and named symbols; and permits storage-free uninitialized `.bss` only
when its section characteristic says so. This covers every `build-host`, `build-target`, `run-host`,
Windows-File-probe, layout-probe, ABI-probe, REL32-link probe, archive-selection probe, generated-Fairy struct-result probe, and unwind-probe
compilation in the local smoke. ADR 0231 now freezes exact internal primary-symbol, REL32, ANY
COMDAT, and associative-COMDAT receipts over two raw AMD64 object vectors, while the same inspector
validates all local MSVC objects. ADR 0232 additionally reads one direct call's object addend and
preferred-image source and target addresses, recomputes `S + A - (P + 4)`, and compares the exact
linked displacement at low and optimized profiles before execution.
ADR 0234 preserves exact relocation section indexes and reuses those two executions to bind the
receipt target's `ADDR64` object addend to the MSVC map address and final pointer, then binds all
three internal-label and `.xdata`-symbol `.pdata` `ADDR32NB` addends to independently mapped RVAs
and the validated final runtime-function entry.
ADR 0233 now parses both Microsoft archive linker members and every contained object, requires the
preferred index to name the demanded and unused members, reads both candidate object initializers,
requires the unused sentinel to live in a non-COMDAT executable section and remain absent from the
final map, and binds the exact MSVC map owner for the demanded archive function and one pick-any
COMDAT to their final PE addresses and candidate value across four input-order executions. It
also carries ADR 0235's selected function root through its direct associative `.pdata` and `.xdata`
children, all three raw `.pdata` addends, exact archive-member map owners, and unique final
runtime-function entry in those same executions. ADR 0236 adds two contributed ANY-COMDAT function
parents with distinct unwind children, binds the selected owner, and requires the losing payload to
be absent from every runtime-function reference and file-backed final section. ADR 0237 adds one
exact generated object and binds `REL32` through `REL32_5` to their distinct
`S + A - (P + 4 + n)` final-image formulas at both profiles. ADR 0241 adds exact storage-class-105
weak aliases and proves both an object-local fallback and a `target.obj` strong override through
their final REL32 values and native results. ADR 0242 proves the COFF extended-relocation sentinel,
65,535 normalized semantic records, exact map ownership, final-record REL32 displacement, and
native result at both profiles. ADR 0238 adds exact `/Z7`
function-targeted CodeView `SECREL`/`SECTION` pairs and binds each final PE RSDS identity to its
ephemeral MSF 7 PDB. ADR 0239 independently resolves that exact source function and its `caller.c`
line through system DbgHelp at both profiles. ADR 0240 additionally binds the native unwind frame's
low `__GSHandlerCheck_SEH` and optimized `__C_specific_handler` tail relocations through exact map
rows to executable final RVAs.
ADR 0243 additionally proves one bounded version-2 bigobj header, 20-byte static-symbol REL32,
exact map owner, final displacement, and native result at both profiles. ADR 0245 proves the two
remaining weak search modes by suppressing one available archive member and extracting another.
It still does not define exported/imported product symbols, remaining relocation formulas,
high-section or bigobj auxiliary/COMDAT layouts, chained-tail relocations,
non-unwind or broader archive retention and COMDAT policies, complete `.pdata`/`.xdata`
content, complete CodeView/PDB record semantics or broader symbolication, or a fresh hosted same-commit object receipt, so
`pe-coff-object-fixtures` remains missing.

The later [Windows weak-linking receipt](../ops/windows-weak-aliases-20261101.md), code `cbd3b26a`,
adds bounded explicit-object chain/cycle/replacement evidence for class-105 ALIAS records and
C `/alternatename` directives. Both roots' selected owners and final REL32 fields are checked
under reversed input order at low/optimized profiles. Cycles without a strong definition fail
in the inspection planner and independently in LINK with LNK2019/LNK1120. Actual CRT startup
selects strong UCRT/VCRuntime initialization definitions; a real SDK data alternative separately
selects its fallback value 0 or a strong C provider's value 7 through checked REL32_1 fields.
The measured Fairy/runtime corpus has no class-105 weak externals, and its one SDK directive
has no root relocation or final map symbol. This evidence adds no Fairy weak syntax or public
ABI, does not reverify historical archive search modes, and does not establish arbitrary
archive/COMDAT removal or change the target's missing-fixture status.

The [default-library and CRT archive receipt](../ops/windows-default-libraries-20261101.md),
code `53d7ed5f`, additionally attributes ordinary `/MT` low/optimized object defaults, searched
absolute archive paths/hashes, loaded startup members and executable final symbol addresses.
The same objects execute with default search disabled and absolute library inputs; absent
required files, suppressed CRT defaults and reduced archives with demanded members removed
produce the recorded LINK failures. Missing OLDNAMES fails default lookup even when it has no
loaded member; explicitly suppressing that unused default succeeds in the control. The five
generated/runtime workspaces and the C controls provide sixteen native executions and twenty
expected link failures. This bounded Go-builder evidence does not admit other CRT modes,
general archive/COMDAT competition, clean-machine distribution or a new target maturity state.

The later [production archive/COMDAT receipt](../ops/windows-archive-comdat-20261101.md), sources
`e9ca8758` and `4f300ea1`, binds five actual CRT objects to both archive indexes and final owners.
It checks the named generated/runtime corpus's 226 COMDAT parents and 462 direct associative
unwind children through retention/discard records and final bytes/fields. Ordinary sections,
NODUPLICATES, ANY and ASSOCIATIVE are observed; duplicate actual startup objects fail with
LNK2005. Existing controlled archive probes verify unrequested-member non-extraction, ANY
competition and the losing parent's absent unwind payload under reversed input order. Twenty
native executions and two expected failures pass. Unobserved selection policies, arbitrary
CRT members, chained/non-unwind associations, runtime unwinding, full debug semantics and
target promotion remain outside this bounded record.

The executable-image path now follows the Microsoft x64 exception directory as well. It requires a
readable non-executable `.pdata` table of sorted nonoverlapping 12-byte `RUNTIME_FUNCTION` entries,
maps every function range to executable code, and maps every DWORD-aligned unwind RVA to readable
file-backed data. Version 1 prolog operations are checked for slot counts and descending code
offsets. Local MSVC 14.51 also emits version 2 records, so bounded short/long epilog descriptors and
spare slots are admitted structurally and reported separately. Minimum exception-handler and chained
tails are checked.

The native unwind probe adds a separate semantic layer above that parser. Local x64 MSVC compiles
the catcher, stack-owning termination frame, and exception raiser separately at low and optimized
profiles. `RaiseException` carries two checked application values into an outer `__except` filter;
the filter walks the captured `CONTEXT` with `RtlLookupFunctionEntry` and `RtlVirtualUnwind` and
requires the raiser, termination frame, and catcher in order. Selecting the handler must then run
the intervening `__finally` exactly once with `AbnormalTermination()` true. The probe is closed C
target evidence and does not add source exceptions or unwind successors to Fairy C. ADR 0240 binds
the frame's exact handler-tail `ADDR32NB` relocation to its final executable target at both
profiles. Mixed-stack walks and C-boundary exception containment now have
[bounded generated-Fairy evidence](../ops/evidence/windows-mixed-stack-20261023.json): separate
Fairy/C objects pass four local low/optimized executions, including callback trap termination
without unwinding. The later [live-handler record](../ops/evidence/windows-mixed-handler-20261024.json)
also checks the suspended C outer frame's exact handler/data addresses and independently saved
caller PC/SP, with six rejected expectation mutations across both profiles. Foreign exceptions
still must not cross Fairy frames. The [v2 epilog record](../ops/evidence/windows-v2-epilog-20261024.json)
checks bounded end-relative pop/ret descriptors against Windows virtual unwinding at actual linked
instruction boundaries with controlled stack/register contexts. The
[chained-unwind record](../ops/evidence/windows-chained-unwind-20261024.json) adds
metadata-derived controlled contexts for linked CRT fragments with nonempty prologs and no frame
register: 16 fragments and 32 contexts per profile include two-link restoration, exact caller PC/SP,
establisher frame, integer restoration and XMM preservation. The later
[zero-prolog record](../ops/evidence/windows-chained-zero-prolog-20261024.json) checks nine
add/pop/ret epilogs and 36 instruction-derived contexts per profile, including registers already
restored before the selected PC. It counts unadmitted CALL/INT3 and other instruction sequences
separately. Those historical records did not test general frame-register forms or XMM save operations. The final-image inspector follows
each chain to a valid primary record, rejecting cycles, excessive inspector depth, mismatched frame
fields and secondary stack changes. A [closed COFF fixture](../ops/evidence/windows-chained-link-20261024.json)
binds both chain tails' six ADDR32NB fields, including nonzero addends, to exact owned map symbols
and final-image values at both MSVC profiles. The fixture executes normally and passes three native
controlled unwind contexts; structurally valid wrong-parent tuples are rejected. It does not prove
compiler emission or archive/COMDAT selection of such chains. Live CRT capture, other epilog
instruction shapes, arbitrary language-specific handler payloads, complete chain equivalence,
production chained-tail relocation and complete hosted fixtures remain unproven; `windows-x64-unwind-fixtures` therefore
remains missing. No runtime feature or dependency is added.

The [2026-11-01 unwind/handler-data receipt](../ops/windows-unwind-completion-20261101.md), sources
`4ae0abbe`, `a025545d` and `01d30ff6`, adds a closed C-specific/simple-GS scope-table proof:
count, relocated ranges/filters/jumps, sentinel 1, GS trailer and live HandlerData agree with
the source object and final PE. Normal, inner-catch and outer-catch paths have exact filter/
finally order; 57 payload mutations fail. Previously unclassified CRT chain fragments now
have entry-only controlled contexts, while decoded epilogs retain instruction-derived states.
A separate fixed RBP/XMM6 platform fixture checks partial prologs, two chain tails, save/restore
and already-restored epilogs. The refreshed v2/chain/mixed matrix passes twenty native runs
(eight expected traps) and 204 controlled contexts. General frame registers, arbitrary handler
grammars/opcodes, production chain emission, live CRT capture and complete hosted conformance
remain unproven; the missing-fixture gate and target maturity are unchanged.

The [same-commit CI wiring](../ops/windows-mixed-stack-ci-20261101.md) retains the existing
mixed-stack suite's ten native observations with live ordered PCs/SPs, handler/data and caller
expectations, synchronous callback results and the private trap receipt. Source/object/image
digests are joined to the verified checkout SHA, requested candidate, workflow revision and
run/attempt without another native invocation. Windows local validation passes; a fresh hosted
pass remains pending. This does not admit retained/asynchronous callbacks, transfer of foreign
exceptions through Fairy, new handler grammars, binary/PDB retention or target promotion.

The later [Windows debug retention/lookup evidence](../ops/windows-debug-retention-20261101.md)
implements a private local store for the exact PE/PDB, Fairy input, generated C, runtime C,
independent objects and map. The named generated-C debugging scope resolves `main` and
`fairyc_debug_boundary` to exact function starts and retained C lines in both MSVC profiles,
in four fresh processes after build-directory cleanup. Image/source/object/PDB hashes and
RSDS/PDB/manifest GUID/age are checked before lookup. Source snapshots permit line-text retrieval
without the original temporary directory. The CodeView pair checker also admits an exact
code-section-end COFF LABEL with no type/auxiliary records or addends, separately recording
that boundary instead of treating it as an instruction address. Other bounds remain intact.
This supersedes the earlier no-retention statement only for this private developer path.
Fairy-source stepping, variables/types, arbitrary optimized/inline/folded function attribution,
complete CodeView/PDB semantics, product debug flags, hosted symbol retention, signed provenance
and target conformance remain outside the verified scope.

The [Windows CRT/DLL dependency receipt](../ops/windows-runtime-dependencies-20261101.md)
adds ordinary import-name/ordinal/IAT inventory, actual child DLL load/unload traces and verified
system-file identities. Five generated-Fairy workspaces at low/optimized select static
`libcmt.lib`, `libucrt.lib` and `libvcruntime.lib` with named startup/initialization map owners;
none directly imports a UCRT/VCRuntime DLL. Runtime resolution of the original rooted adapter's
three `ntdll` functions, the developer tool's seven DbgHelp functions and its PSAPI memory probe
is separately exercised. Twenty-one named executions pass without a developer PATH; two altered
images fail at the loader with missing-DLL/missing-entrypoint statuses, and six changed-copy
runtime controls return `ERROR_PROC_NOT_FOUND`. Every observed DLL path/hash is recorded; system
`msvcrt.dll` and, in the Go/tool paths, `ucrtbase.dll` are still observed indirectly. These facts
do not imply `/MD`, an application-local redistributable, complete path coverage or clean-machine
deployment. Bound/delay imports remain explicit unsupported cases in the private inspector.

This executable description is target data, not conformance evidence. Its evidence block names the
existing `scalar-and-flat-copy-resource-tagged-c11` subset, keeps `emittable`, `conformant`, and `supported` false, and
retains the missing complete-runtime and complete-standard-library gates. ADR 0214 records the first
hosted Linux receipt; the current receipt above fulfills the later baseline/provisioning gates.
`fairyc experimental target-spec x86_64-linux-gnu` exposes that
same immutable data without probing the host.

The Windows evidence block reports `scalar-and-llp64-c-scalar-c11` while keeping all maturity
booleans false. `Stage0WindowsMSVCProfile` binds generated C to the Windows TargetSpec, emits
four-byte `c::long` assertions, rejects unavailable `c::ssize_t`, and is executed through the
checked-in `build-target` example. That example crosses SystemHeap allocate/deallocate with a
24-byte pointer/`usize`/`usize` record, crosses Buffer initialize/zeroed-resize/drop with a nested
32-byte record, crosses private Arena/Region records, crosses String/CString/CStr lifecycle with
private views and 8-byte result returns, then calls `fy_std_text_utf8_valid_v0` using a null `ptr u8`
and zero `usize`. Buffer, Arena, and owned text close over their declared dependencies; the Windows
support resolver links only SystemHeap, Buffer, Arena, text
view, owned text, and scalar runtime, while every other foreign symbol fails closed. The SystemHeap C source receives a target-only
16-byte maximum-fundamental-alignment definition matching the Windows x64 `malloc` contract. It
lists the still-incomplete LLP64 layout-probe evidence, complete bidirectional source-level and
independently inspected Microsoft x64 crossings,
PE/COFF object and unwind fixtures, complete runtime and standard library, hosted
Windows receipt, toolchain baseline, and provisioning gates. The local
eight-case layout probe, twelve-case same-MSVC C crossing, and three-case native unwind probe are
joined by one same-MSVC generated-Fairy small/large struct-result crossing under C11 and C17
consumer modes and remain deliberately
insufficient to clear those markers.

`experimental run-target` consumes the same Windows target unit and closed support closure, then
validates and executes a temporary PE. Its exact signed `i32` result and product-trap mapping are
process/CLI observations rather than a native Fairy calling-convention or stable ABI promise. The
command adds no export, callback, dynamic-library, object, or distribution surface and does not
change the false maturity flags.

## `ToolchainSpec`

Toolchain data includes C dialect, compiler and linker driver identities, version fingerprint, sysroot, libc family and baseline, startup objects, default libraries, dynamic loader, sanitizer capabilities, required flags, and local capability resolution. Local installation paths are resolution results, not target semantics.

The current constrained-C driver now binds each resolved Clang or GCC record to a known target ID
before host or libc probing. It still has no frozen glibc or compiler-version baseline, so those
requirements remain missing evidence rather than invented values in `TargetSpec`.

## Conformance fixtures

Layout fixtures cover size, alignment, offsets, padding, nested structs, fixed arrays, explicit C enums, pointer fields, and rejected types. They include small register-sized aggregates and larger aggregates that exercise memory and hidden-return paths.

Native source-level call fixtures are eventually bidirectional: Fairy-to-C and C-to-Fairy. The host-independent v0
classification fixtures already cover integer and floating register exhaustion, mixed arguments,
pointers, by-value structs, and hidden aggregate returns. Native crossings must additionally cover
narrow signed and unsigned values, nested aggregates, null raw pointers, and the permitted callback
form before the target can claim that source-level gate. The current shared generated-Fairy
struct-result probe covers one register and one hidden return in both Linux compiler directions and
in both local MSVC profiles under C11 and C17 consumer modes; it does not yet cover aggregate parameters, mixed INTEGER/SSE source
records, nested-result interaction, or a C-to-Fairy export direction.

The planned transport matrix uses Clang as the primary compiler and GCC as an independent compiler, each at low and optimized profiles. Sanitizers supplement but do not define conformance.

## Later profiles

`x86_64-linux-musl` needs a separate libc, startup, sysroot, dynamic-loader, and static-distribution profile even though its CPU ABI is SysV-derived. The declared `x86_64-windows-msvc` TargetSpec still needs complete executable LLP64 layout coverage plus hosted evidence, independent or register-inspected four-slot call evidence, broader and bidirectional source-level Fairy crossings, a fresh hosted receipt for the exact synthetic COFF fixture and strengthened live-object/archive inspectors, remaining relocation formulas and chained unwind tails, non-unwind and broader archive/COMDAT policies, complete version-2/handler-payload/chain and Fairy/foreign-frame unwind fixtures, complete UCRT/VCRuntime and deployment evidence, and debug fixtures before any maturity promotion.

## External references

- x86-64 psABI project: <https://gitlab.com/x86-psABIs/x86-64-ABI>
- Microsoft x64 calling convention: <https://learn.microsoft.com/en-us/cpp/build/x64-calling-convention?view=msvc-170>
- Microsoft `RaiseException`: <https://learn.microsoft.com/en-us/windows/win32/api/errhandlingapi/nf-errhandlingapi-raiseexception>
- Microsoft `RtlVirtualUnwind`: <https://learn.microsoft.com/en-us/windows/win32/api/winnt/nf-winnt-rtlvirtualunwind>
- Microsoft x64 prolog and epilog: <https://learn.microsoft.com/en-us/cpp/build/prolog-and-epilog?view=msvc-170>
- Microsoft structured exception handler syntax: <https://learn.microsoft.com/en-us/windows/win32/debug/handler-syntax>
- musl reference manual: <https://musl.libc.org/doc/1.0.0/manual.txt>

These sources constrain target profiles; they do not define Fairy C source semantics.

## Allocator callbacks

The optional native `std::allocator` callback table and ownership requirements follow [ADR 0602](../adr/0602-allocator-owned-storage.md).

## SIMD values

The 128-bit values in [ADR 0603](../adr/0603-simd-intrinsics.md) use a private native representation. No public C vector calling convention is defined.

## Inline assembly

[ADR 0604](../adr/0604-inline-assembly.md) uses GNU extended assembly on
x86_64-linux-gnu. The compiler allocates general registers and respects
declared clobbers. The supported instructions introduce no new calling
convention, stack changes, function calls or exported symbols.
