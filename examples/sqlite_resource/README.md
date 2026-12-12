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
borrows the database and keeps a private `Statement` in that scope. It
returns an integer, so the statement cannot escape through the result.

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
