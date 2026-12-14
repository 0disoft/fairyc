# Ownership and range proofs in the LLVM backend (2.17)

The Go driver still requires verified MIR. These optimizations apply to
LLVM lowering, including development builds. They do not change the
language, external ABI, source lock or C backend.

```fy
update(a: view i32, b: edit i32) {
    *b = *a + *a
}

main() -> i32 {
    a: [4]i32 = [1, 2, 3, 4]
    var i: usize = 0
    var s := 0
    for i < a.len {
        s += a[i] + a[i]
        i += 1
    }
    var r := 0
    update(view s, edit r)
    return r
}
```

Use this as the main source in a language 22 console project.
The program returns 40. Compare the input IR and optimized machine code.

```sh
fairyc emit --ir
fairyc inspect --bounds --cost
fairyc inspect --function update --asm --registers --release
```

## What the counters mean

| Option | Field | Static lowering decision |
| --- | --- | --- |
| bounds | provenBoundsChecks | MIR array checks replaced by a branch to the success edge |
| cost | exclusiveLoanArguments | Direct scalar borrow arguments with call-site noalias, nonnull, alignment and dereferenceable byte count |
| cost | reusedBorrowLoads | Repeated reads through a shared scalar borrow served by an earlier value in the same block |
| cost | promotedLocals | Local storage slots replaced by SSA values |
| cost | directDrops | Verified drop sites lowered without a dynamic liveness test |

These are site counts before LLVM optimization, not runtime frequencies.
The original boundsChecks total includes proven checks. Unreachable trap
blocks can still appear before dead-code elimination. The separate
optimizedBoundsTrapSites measure can include merged traps or be unknown.
See [native inspection](0024-native-inspection.md).

## Limits

- A constant index must fit the array. Other proofs follow unique predecessors
  from a successful earlier check or a strict unsigned comparison with a
  constant or fixed array length. The proof stops at joins, calls, changed
  or address-exposed indices and a bounded search limit. There is no
  speculative pre-loop trap. Bounds and arithmetic failures keep their order.
- A leaf analysis follows simple copies of scalar loans to classify reads
  and writes. Opaque or mixed access loses the corresponding attribute.
  Only a direct, single-use local loan from a uniquely addressed slot to
  a classified internal parameter qualifies for call-site exclusivity.
  Raw and foreign arguments receive no such promise. Callee access summaries
  participate in caller IR cache identity.
- Single-block values can flow straight from construction to a use or
  return. Addressed slots, values crossing blocks and resources retain
  storage. Short array literals can be built as aggregate values. The
  zero and nonzero paths of a memory comparison still join through storage.
- Resource verification requires equal live states at joins and live
  owners at drops. Ordinary initialization, movement and drop paths can
  therefore avoid a redundant flag. Explicit flags or other slot definitions
  retain the dynamic path. Destruction order, active payload checks and
  [cleanup evidence](0022-native-ownership.md) are unchanged.

The IR unit and final cache keys changed. Rebuilding with the previous
compiler restores its lowering without editing sources.
