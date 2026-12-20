# ADR 0605 — Binary32 arithmetic and checked integer conversions

Accepted for v3.13.0 in name-first source. See the
[executable example](../../examples/f32_math/src/main.fy).

## Decision

An unconstrained floating literal defaults to f32. Explicit f64 literal
contexts retain their existing storage semantics. Unary signs and binary
`+`, `-`, `*`, `/` operate on f32 values. Both binary operands must have
the same type. Integer literals require an explicit conversion when used
as floating operands. Remainder and general f64 arithmetic remain excluded.

Each step rounds to binary32 under the default round-to-nearest, ties-to-even
environment. Do not contract multiply and add or enable fast math. Zero
divided by zero produces NaN. A nonzero finite value divided by signed zero
produces infinity with the corresponding sign. NaN is unequal to all values,
including itself, and makes each ordered comparison false. Arithmetic makes
no promise about NaN payloads.

| Explicit cast | Rule |
| --- | --- |
| i32 or u32 as f32 | Round to nearest, ties to even. 16777217 rounds to 16777216. |
| f32 as i32 | Truncate toward zero. Valid binary32 inputs satisfy −2³¹ ≤ x < 2³¹. |
| f32 as u32 | Truncate toward zero. Valid inputs satisfy −1 < x < 2³², including −0.75. |

An invalid conversion, including NaN or infinity, traps with
`integer-overflow`. Constant evaluation reports E4303. Nonfinite intermediate
values can participate in constant comparisons. Named f32 constants must
remain finite to fit the existing MIR literal representation.

## Implementation and consequences

Float arithmetic bypasses integer overflow and division checks. A scalar
cast from f32 includes its own ordered range check before the C conversion
or LLVM fptosi/fptoui instruction. C uses a volatile temporary at each
arithmetic step to prevent implicit contraction. This may cost extra memory
traffic. LLVM emits ordinary floating instructions without fast-math flags.
The interpreter and constant evaluator use binary32 operations and share
the range predicate. Existing ownership, borrow and ABI rules still apply.
Browser callers continue to use the opt-in f32 word interface.
