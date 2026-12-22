# 0613. Fixed-width arithmetic through explicit intrinsics

Status: experimental, Fairy C 4.26 development builds.

## Decision

Keep [integer field transport](0480-repr-c-integer-field-transport.md),
existing literals and existing operators unchanged. The name-first syntax
already admits typed u64 literals and comparisons. Use the bits namespace
for explicit operations with distinct checked, wrapping and saturating
contracts. The legacy module grammar does not gain these calls.

The [signature table](../../internal/hir/fixed_integer.go) drives type
checking and MIR verification. The operations use the existing safe
intrinsic representation. They have no host authority, allocation, wait
or unchecked pointer requirement. There is no new serialized field.
Use the interpreter, C backend or Emscripten C path. The experimental
LLVM native backend remains outside this profile.

## Calls

In the table omit the common prefix `bits.`. Unless otherwise specified,
operands and successful results are u64. Checked calls return a Result
with a u32 error. A function returning `u64 fails u32` can propagate it
with `try`. A scalar wrapper can use `catch err { return err }` if its
return type is u32.

| Function | Meaning |
| --- | --- |
| u64_from_words(low, high) | Combine two u32 words in numeric low-first order |
| u64_low(x), u64_high(x) | Extract a u32 word |
| u64_from_i64_bits(x), u64_to_i64_bits(x) | Reinterpret all bits from or to i64 |
| u64_cmp(x, y) | Return i32 −1, 0 or 1 in unsigned order |
| u64_and, u64_or, u64_xor, u64_not | Two operands except unary complement |
| u64_checked_shl, u64_checked_shr | Logical shifts by a u32 count. Discard shifted-out bits and reject counts above 63 |
| u64_checked_u32, u64_checked_i64 | Value-preserving conversion to the named type |
| u64_checked_add, u64_checked_sub, u64_checked_mul | Exact arithmetic with range checking |
| u64_wrapping_add, u64_wrapping_sub, u64_wrapping_mul | Arithmetic modulo 2⁶⁴ |
| u64_saturating_add, u64_saturating_sub, u64_saturating_mul | Clamp to the closed interval from zero to 2⁶⁴−1 |
| u64_checked_div, u64_checked_rem | Unsigned quotient and remainder |
| i64_checked_div, i64_checked_rem | Two i64 operands and i64 success. Truncate toward zero, remainder has the dividend's sign or is zero |

Error 1 means out of range, including subtraction below zero and **both**
signed operations on the minimum i64 and −1. Error 2 means zero divisor.
Error 3 means invalid shift count. No failed operation publishes a wrapped
payload. The caller owns guest trap mapping, policy and Fuel accounting.

## Consequences

The C path checks the range before signed division and narrowing and uses
unsigned arithmetic for modulo results. The interpreter reuses the internal
u64 arithmetic oracle. Byte order and target pointer width cannot affect
numeric word construction. Scalar libraries allow direct checked-result
temporaries inside a function. Their external signatures remain scalar.
The [executable fixture](../../examples/fixed_integer/src/main.fy) uses
the frame.update profile for its probe. Its differential-test exports use
opcodes 0 through 4 for add, subtract, multiply, divide and remainder.
The test adapter returns a separate status and uses zero as a placeholder
for a rejected division. The placeholder has no meaning in the language.
