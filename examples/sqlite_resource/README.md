# SQLite ownership walkthrough

This executable runs seven cases against the SQLite C library. It uses
in-memory databases and fixed queries. It never needs a database file,
credentials or a server.

## Run on Ubuntu AMD64

Install the SQLite development package (`libsqlite3-dev`) alongside the
native GCC toolchain. From this directory run the Go CLI.

```sh
fairyc check --locked
fairyc lock --native
fairyc run --locked
fairyc lock --native --release
fairyc run --locked --release
```

The [Linux manifest](fairy.linux.json) adds `-lsqlite3` after the application
objects. The compiler itself has no SQLite dependency. The supplied
[Windows manifest](fairy.windows.json) expects an MSVC-compatible
`sqlite3.lib`, matching header and any required DLL. Windows execution
has not been verified.

## Follow ownership

[sqlite.fy](src/sqlite.fy) wraps an opaque handle in a `Database` before
checking the open status. SQLite can return a handle on error. The owner
closes every non-null handle when leaving scope. The `query` function
borrows the database and calls `prepare(db, scenario)?`. The public
`prepare` factory declares `@depends_on(db)`. Its `Statement` stays in
the caller's scope, including when a step fails. Try binding
`let statement = sqlite::prepare(ref db, scenario)?;` before
`sqlite::close(db);` in `run_case`. The compiler rejects the close
even if the statement has no later reads.

[main.fy](src/main.fy) propagates errors with `?`. Calling `close(db)`
consumes the database. Its cleanup runs before control returns to the
caller. The example checks close status in the test adapter. A production
wrapper would need a policy for reporting close failures to callers.

The [adapter](native/sqlite_adapter.c) records open handles (O), prepared
statements (P), steps (S), finalizations (F), closes (C) and a check after
explicit close (X). It checks the order, return codes and remaining handles
for every case, then exits through the Fairy caller with status 1 on failure.

| Case | Result | Events | What happens |
| --- | ---: | --- | --- |
| success | 42 | OPSFC | Read the result of `SELECT 6 * 7` |
| open-error | -10 | OC | Invalid URI mode returns an error and a handle |
| no-handle | -10 | - | Inject a failure before acquiring a handle |
| prepare-error | -20 | OC | Invalid SQL produces no statement |
| step-error | -30 | OPSFC | Integer overflow during evaluation |
| early-return | -40 | OPFC | Return after preparation, before stepping |
| explicit-close | 42 | OPSFCX | Check both handles are gone immediately after close |

The adapter is a single-threaded test instrument for one connection and one
statement. It does not implement a general SQL binding. Ownership checks
cover Fairy values. The adapter separately observes the C calls.

## Try a rejected move

In a working copy, add another `sqlite::close(db);` immediately after the
first one in `run_case`. Run `fairyc check`. The compiler reports `E1101`
at the second call and points to the binding and first move. A query using
`ref db` after the close is also rejected. Restore the source and lock
before running the locked example again.

## Check the C ownership helpers

Run this separate C11 probe on Ubuntu from the example directory.
The generated header wraps the adapter's existing C symbols.

```sh
fairyc ffi-check sqlite --header native/sqlite_adapter.h
fairyc ffi-check main --header native/sqlite_adapter.h
mkdir -p build
fairyc ffi-wrap sqlite > build/handles.h
fairyc ffi-wrap sqlite --check build/handles.h
gcc -std=c11 -Wall -Wextra -Werror -Ibuild native/wrapper_probe.c native/sqlite_adapter.c -lsqlite3 -o build/wrapper-probe
./build/wrapper-probe
```

The probe deliberately requests a premature close. The adapter refuses
it and the wrapper leaves the database handle intact. Finalization after
a failed step clears the statement handle even on a nonzero status. The
probe exits zero when these checks and the final close succeed.

## Generated handle results in v3.1

Use the Go CLI and the language 23 [results template](results/src/sqlite.fy).
From this directory, copy the template and shared adapter to a scratch
directory. On Ubuntu with SQLite development headers, run the following.

```sh
work=$(mktemp -d)
cp -R results/. "$work/"
cp native/sqlite_adapter.c native/sqlite_adapter.h "$work/"
cd "$work"
fairyc check
fairyc ownership-diff --contracts . > review.json
fairyc ffi-wrap sqlite --results > handles.h
fairyc ffi-wrap sqlite --results --review review.json --check handles.h
fairyc build --backend c --release
./build/sqlite-results
fairyc build --backend native --release
./build/sqlite-results
```

The [probe](results/result_probe.c) checks the same seven outcomes and event
sequences as the handwritten example. It then tries to close a database with
a live statement. The failed close must return the original database handle.
The probe finalizes the statement before explicitly closing the database again.
A successful run exits with zero. The native build uses LLVM for Fairy C
and the system C compiler for the probe and adapter.

For each supported acquisition, the generated C11 functions return a struct
with `status` and a distinct `owner` type. Inspect both fields on every path.

- `fairyc_acquire_demo_open` can return a non-null owner even on error.
- `fairyc_acquire_demo_prepare` expects an empty output on failure. A non-null
  handle on that edge violates the declaration and aborts the process.
- `fairyc_release_demo_open(&db.owner)` clears the input. A failed close
  transfers ownership to the returned result. There is no implicit retry.
- `fairyc_release_demo_prepare(&stmt.owner)` consumes the statement even
  when finalization reports an error. Passing an empty owner to release aborts.

C callers must move owners by convention, avoid copying them, and explicitly
handle every returned owner. The generator supports declared i32 status
functions with one owned `void **` output, i32 or borrowed opaque and i32
pointer inputs, and a paired single-handle i32 consuming release. Missing
release policies and incomplete status transitions prevent generation.

To regenerate without sources, use `fairyc ffi-wrap sqlite --results --review
review.json` with trusted single-workspace CLI output (8 MiB maximum, preserve
field order). The CLI checks the v7 identity format, declaration shapes and
ownership transitions. It cannot authenticate the report or verify that a
linked library honors the declarations. Recheck against sources when available.
The original C symbols and handwritten wrappers remain available. Switch back
one call site at a time, keeping each handle under one ownership policy.
