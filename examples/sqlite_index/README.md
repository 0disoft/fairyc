# SQLite file index on Ubuntu AMD64

This example combines [file search](../file_search) with the
[SQLite resource pattern](../sqlite_resource). It indexes regular files
immediately inside one directory. Each row stores a UTF-8 path, the number
of lines and the number of lines containing the case-sensitive bytes
`error`. Matches can cross a 4 KiB read boundary. Subdirectories,
links and the reserved names `index.sqlite3` and its journal, WAL and
shared-memory files are skipped.

## Run a local build

Install GCC, the SQLite development headers and Python 3. Extract the
Fairy C v1.18.0 Linux AMD64 archive into a fresh directory and put the
directory containing `fairyc` on PATH. From this example directory run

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

Run the executable in a fresh directory. Each successful scan replaces
the entire `file_index` table in **index.sqlite3 in the working directory**.
Use a dedicated directory, separate from existing databases.

```sh
exe="$PWD/build/sqlite-index"
work=$(mktemp -d)
mkdir "$work/files"
printf 'hello\nerror here\n' > "$work/files/log.txt"
(cd "$work" && "$exe" files)
python3 - "$work/index.sqlite3" <<'PY'
import sqlite3, sys
print(sqlite3.connect(sys.argv[1]).execute("SELECT * FROM file_index").fetchall())
PY
```

Expect `lines=2 matches=1` and `[('files/log.txt', 2, 1)]`.
Run `python3 verify.py` to exercise both profiles, check the stored rows,
force a failed insertion and confirm rollback in an isolated workspace.

## Ownership review

The database belongs to main. The statement borrows its lifetime through
the `db.prepare()` method marked `@depends_on(this)`. The scope in `scan_directory` finalizes the statement
on success and early return. Moving the database before its dependent
statement is closed is diagnosed as E1110. The C adapter uses bound
parameters and copies the path before the next iteration. SQLite rolls
back an uncommitted scan on close. The report marks database cleanup
conditional because SQLite can refuse a close. A console error after
commit does not undo the index.
