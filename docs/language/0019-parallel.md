# Scoped jobs and language 22 tooling

In the 2.9 Go CLI, `new` uses language 22 for console projects.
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

A scope holds 1–64 jobs. Every normal exit waits for all jobs. Job order
and simultaneous execution are unspecified. The Linux C11 implementation
uses a queue per scope. The caller drains it with up to three pthread
workers. If a thread cannot start, available workers finish the queue.
A nested scope inside a worker in the same C translation unit runs locally.
There is no process-wide thread limit, cancellation or detached handle.

- Call a baseline internal void function with one named capture. Use
  `view x` for shared scalar reads and `edit x` for exclusive scalar access.
  Two edits of x, or a view and an edit of x, are rejected.
- Use `move packet` to transfer a resource with scalar fields. Usual move,
  borrow and cleanup rules apply. Raw pointers, C handles and aggregate
  borrows are outside this subset. The checks cover captures. Authors
  remain responsible for side effects of unsafe code inside a worker.
- For an `atomic.new` local, a separate scope can contain only
  `spawn atomic.fetch_add(edit counter, 1, relaxed)` jobs. Use an integer
  literal for the increment. Each job discards the previous value.
  Use `atomic.load(view counter, acquire)` after the join.
- Use `check --backend c` and `build --backend c`. The interpreter, LLVM
  backend and C++ output reject parallel jobs. Ordinary `check` verifies
  source semantics and MIR independently of the output backend.

## Language 22 examples

From the repository root, choose a new destination and run
`python3 examples/language22.py file_search /tmp/search22`. Use
`sqlite_resource` or `sqlite_index` with a separate destination to reuse
the C adapters. The SQLite projects need SQLite development files.
The indexer also needs zlib. In the resulting directory run
`fairyc check --locked`, then `fairyc prepare --all` and `fairyc build --locked`.
The language 21 projects stay available for older clients and benchmark scripts.

New unlocked language 22 projects use SDK 2.1.0 with name-first
`std.io` and `std.process`. Other modules share the previous SDK sources.
Existing SDK 2.0.0 locks remain readable. Language 21 keeps its original SDK.
Use [migration](0010-name-first.md) for existing packages.
