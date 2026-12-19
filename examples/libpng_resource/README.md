# libpng writer ownership

The C adapter creates a writer and its info structure and sets a 42-pixel
image width. Fairy C adopts the successful output, borrows it to read the
width and destroys both structures through the writer's cleanup. The adapter
tracks one live writer. A deliberately incompatible version exercises libpng
initialization failure.

| Path | Result | Acquired | Destroyed |
| --- | ---: | ---: | ---: |
| Normal return | 42 | 1 | 1 |
| Initialization fails | -10 | 0 | 0 |
| Early return | -20 | 1 | 1 |
| Move to finish | 42 | 1 | 1 |

Use the amd64 native toolchain and Clang for header inspection. Install
`libpng-dev` on Ubuntu. On Windows make png.h and libpng16.lib available
to the selected MSVC toolchain and put the matching DLLs on PATH.

Run from this directory with a local CLI. The committed lock pins sources.
Preparing the native build updates the lock for your host.

```sh
fairyc check --locked
fairyc bind native/png_adapter.h --suggest-contracts
fairyc ffi-check image --header native/png_adapter.h --ownership-report --strict
fairyc prepare --all
fairyc run --locked
fairyc run --locked --release
```

## Run all three library examples

Also install SQLite and zlib development files (`libsqlite3-dev` and
`zlib1g-dev` on Ubuntu, sqlite3.lib and zlib.lib with headers and runtime
dependencies on Windows). From the repository root run

```sh
FAIRYC_TEST_RESOURCE_LIBS=1 go test -count=1 ./internal/cli -run '^TestResourceLibraryMatrix$'
```

In PowerShell set `$env:FAIRYC_TEST_RESOURCE_LIBS = "1"` before running
the same Go command. The test prepares temporary copies and compares exact
events and cleanup counts in both profiles. Without the environment variable
it only checks sources, header proposals and ownership reports.
