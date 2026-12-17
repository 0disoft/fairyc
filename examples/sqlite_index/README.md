# SQLite file index on Ubuntu AMD64

This example combines [file search](../file_search) with the
[SQLite resource pattern](../sqlite_resource). It recursively indexes regular files
under one directory to a depth of 64. Each row stores a UTF-8 path, the number
of lines and the number of lines containing the case-sensitive bytes
`error`. Matches can cross a 4 KiB read boundary. Directory entries marked as links and the reserved names `index.sqlite3` and its journal, WAL and
shared-memory files are skipped.

## Run a local build

Install GCC, SQLite with JSON support, zlib, development headers for
both libraries and Go with cgo enabled for the verifier. Put the current Fairy C compiler on PATH. From this example directory run

```sh
fairyc --version
fairyc check --locked
fairyc prepare --all
fairyc ffi-check sqlite --header native/sqlite_adapter.h --ownership-report
fairyc explain ownership src/main.fy:76
fairyc build --locked
fairyc build --locked --cache --explain-cache
fairyc build --locked --release
```

The checked-in lock pins source inputs. Preparing it adds local native
profiles. After a source edit, rerun `fairyc prepare --all` and
`fairyc build --locked --cache --explain-cache` to inspect reuse.
A custom GCC header search path can disable native image reuse.

Run the executable in a fresh directory. Each successful scan synchronizes
the `file_index` table in **index.sqlite3 in the working directory**.
Use a dedicated directory, separate from existing databases.

```sh
exe="$PWD/build/sqlite-index"
work=$(mktemp -d)
mkdir "$work/files"
printf 'hello\nerror here\n' > "$work/files/log.txt"
(cd "$work" && "$exe" files)
(cd "$work" && "$exe" --find log.txt)
```

Expect `lines=2 matches=1` and `a JSON record with path `files/log.txt`, two lines and one match`.
## Refresh, search and export

Run the same command again from the same working directory. A scan records
visited paths in a temporary table. The persistent `file_stamp` table tracks
device, inode, size and nanosecond modification and change times. Existing
indexes without stamps are rescanned once. Unchanged files skip content
reads and inserts. This is a metadata cache, so use a fresh database for
a forced rebuild. Avoid concurrent changes to the input tree. Failed reads,
changed stamps during a read or failed inserts roll back the scan. A
successful scan removes rows outside the current tree, including deleted
files. The database belongs to one scan root at a time.

```sh
(cd "$work" && "$exe" --find log)
(cd "$work" && "$exe" --export > results.jsonl.gz)
gzip -dc "$work/results.jsonl.gz"
```

Search matches a literal case-sensitive path substring. Export streams
all rows as gzip-compressed JSON Lines. Both operations open the database
read-only and sort by path. Keep the export outside the indexed tree.
Run `CGO_ENABLED=1 go run ./_verify` for both profiles, nested files, unchanged scans,
query and gzip checks, forced insertion failure, rollback and stale rows.

The local header is listed in `fairy.native-inputs.json`. To exercise the
[signed review workflow](../../docs/package/local-registry-preparation-v1.md#hand-off-a-reviewed-executable)
with temporary registry dependencies, run this from the repository root
using an absolute compiler path and system-visible SQLite and zlib headers.

```sh
FAIRYC_TEST_SQLITE_INDEX=1 FAIRYC_RELEASE_COMPILER="$(command -v fairyc)" \
  go test -count=1 -v ./internal/cli -run '^TestReleaseInstalledRegistryUpdateReview$'
```

The test generates a verified-local review ZIP, builds the optimized
candidate, packs and verifies the handoff offline and runs the executable.
The fixture and its receipt are temporary.

## Ownership review

The database belongs to main. The statement borrows its lifetime through
the `db.prepare()` method marked `@depends_on(this)`. The scope in `scan_directory` finalizes the statement
on success and early return. Moving the database before its dependent
statement is closed is diagnosed as E1110. The C adapter uses bound
parameters and copies the path before the next iteration. SQLite rolls
back an uncommitted scan on close. The report marks database cleanup
conditional because SQLite can refuse a close. A console error after
commit does not undo the index.

## Trace ownership during a real scan

Run the [ownership demo](_verify/ownership.go) from this directory with the
same dependencies as the regular build. Set `FAIRYC` to an absolute compiler
path if needed.

```sh
CGO_ENABLED=1 go run ./_verify --ownership
```

The demo builds a temporary copy in development and release modes. It creates
its own databases, so you can run it beside an existing index. The sample
includes an apostrophe in the path, a match split across reads, a repeated
match on one line and an unterminated final line. Expect the stored row
`("files/A's.txt", 3, 2)`.

In [scan_directory](src/main.fy), `let sqlite::Statement stmt = db.prepare()?;`
ties the statement to the database. The [Fairy wrapper](src/sqlite.fy)
owns a single writer handle. The [C adapter](native/sqlite_adapter.c)
groups four prepared SQLite statements in that writer. Two more statements
compute totals on success.

| Scan outcome | What happens before the connection closes |
| --- | --- |
| Success | Both totals queries finish, then the writer releases its four statements. |
| Missing directory | The early return releases all four writer statements. |
| Insert rejected by a trigger | The writer releases all four statements. The previous rows and file stamps survive. |
| Incompatible table | The third prepare fails. C releases the first two statements before returning the error. |
| Database path is a directory | SQLite returns an error with a handle. Fairy cleanup closes it without preparing a statement. |

[Trace hooks](trace_sqlite.h) observe the adapter's calls to the real SQLite
library only in the temporary build. Each numbered prepare must have one
matching finalize. The demo also checks for outstanding statements before
close and requires a successful close. The ordinary executable has no hooks.

Two temporary source edits demonstrate compile-time diagnostics. The helper
`close_db` takes a database by value, consuming it even with an empty body.

```c
let stmt = db.prepare()?;
close_db(db);  // E1110 because stmt still depends on db
```

```c
close_db(db);
close_db(db);  // E1101 because the first call moved db
```

The demo checks the diagnostic code, the rejected argument and the related
ownership locations. The compiler checks the Fairy lifetime contract.
The traces show how the C implementation behaves on these five paths.

## Language 22 kernel variant

Run `CGO_ENABLED=1 go run ./_verify --kernels` with the development compiler. This
uses the language22 sources and lock in an isolated workspace with the
same C adapter. It checks the generated resource declarations against
handles.json, then runs both profiles with the word split at a 64 KiB
aligned buffer boundary. The default invocation retains the original
4 KiB example. Regenerate the handle section from this directory with
`fairyc bind native/sqlite_adapter.h --contracts handles.json` after
reviewing any ABI or ownership changes. Keep the remaining handwritten
query functions. Use `fairyc bind native/sqlite_adapter.h --review` to
inspect unsupported pointer signatures without assigning ownership.
