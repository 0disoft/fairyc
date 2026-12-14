# Scoped jobs and language 22 tooling

In the 2.13 Go CLI, `new` uses language 22 for console projects.
The [complete example](../../examples/parallel/src/main.fy) exercises all
three capture modes and the shared atomic operation.

```fairyc
increment(n: edit i32) {
    *n = *n + 1
}

main() -> i32 {
    var a := 1
    var b := 2
    parallel {
        spawn increment(edit a)
        spawn increment(edit b)
    }
    assert(a == 2)
    return b - 3
}
```

## Split borrows and results

Run `fairyc examples --topic parallel` to print the
[split example](../../examples/parallel_split/src/main.fy). In the example
directory on Linux, run the following commands.

```sh
fairyc check --backend c
fairyc build --backend c --release
FAIRYC_PARALLEL=pool ./build/parallel-split
```

A block holds 1–64 direct jobs. The compiler prepares all arguments before
running the queue. Each internal baseline worker takes at least one argument.
Use a plain scalar name or literal for a copy, `view x` for shared reads,
`edit x` for exclusive access and `move packet` to transfer a resource with
only scalar fields. Existing borrow, move and drop rules remain in force.
Pointers, C handles, foreign calls and aggregate results are excluded.
Authors remain responsible for side effects inside unsafe worker code.

```fairyc
sum(data: view []i32) -> i32 {
    var total := 0
    for item in data {
        total += item
    }
    return total
}

main() -> i32 {
    data: [4]i32 = [1, 2, 3, 4]
    parallel {
        left := spawn sum(view data[0..2])
        right := spawn sum(view data[2..4])
    }
    return left + right - 10
}
```

A scalar result requires an immutable binding. It belongs to the enclosing
lexical block and is readable only after the closing brace. A job cannot
use an earlier result from its own batch. Void calls have no binding. Jobs
cannot branch out of the block. All jobs join on normal completion, including
when a worker returns early. Fatal runtime traps retain process exit semantics.

- Static ranges use half-open decimal bounds on named scalar arrays and
  their ordinary struct fields. Omitted bounds on fixed arrays default to
  zero and the array length. Empty and out-of-bounds ranges are rejected.
  Shared ranges may overlap. An edit must be disjoint from every other
  access to the same storage. Separate array fields are independent.
- A slice parameter can be subdivided with the same borrow mode and an
  explicit end bound. Its length is checked at runtime. Use an immutable
  `usize` parameter for a dynamic partition, e.g. `edit data[..pivot]`
  and `edit data[pivot..]`. A bounds trap occurs before launching workers
  unless `0 < pivot < data.len`. Different pivots or mixing static and dynamic
  bounds cannot prove disjoint writes. Arbitrary computed ranges are excluded.
- Local atomic updates may share a batch with ordinary jobs. Use
  `fetch_add`, `fetch_sub`, `exchange` or `compare_exchange` with literal
  values and legal memory orders. Their results are discarded. Read the
  counter with `atomic.load` after join. Scheduling order is unspecified.

## Linux C11 execution policy

Set `FAIRYC_PARALLEL` on the executable. The default `scope` creates
up to three helper threads per batch. `pool` starts up to three reusable
helpers on the first multi-job batch. `serial` runs the same queue on the
caller. Unknown values use the default. One caller participates alongside
the helpers. A shared admission lock keeps nested or concurrent batches
local when the helper team is busy. If a thread cannot start, the remaining
workers and the caller drain the queue. Programs without jobs omit this
support. The interpreter, LLVM and C++ output still reject parallel jobs.
Rebuild cached parallel MIR from source after upgrading. See the
[compiler contracts](0020-compiler-contracts.md).

## Language 22 examples

From the repository root, choose a new destination and run
`python3 examples/language22.py file_search /tmp/search22`. Use
`sqlite_resource` or `sqlite_index` with a separate destination to reuse
the C adapters. The SQLite projects need SQLite development files.
The indexer also needs zlib. In the resulting directory run
`fairyc check --locked`, then `fairyc prepare --all` and `fairyc build --locked`.
The language 21 projects stay available for older clients and benchmark scripts.

SDK 2.1.0 introduced name-first `std.io` and `std.process`.
See [SDK selection and migration](0021-language-sdk.md) for 2.2.0.
