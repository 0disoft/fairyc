# zlib stream ownership

On Linux AMD64 use GCC and the Ubuntu package `zlib1g-dev`.
On Windows AMD64 the native manifest expects zlib.lib with zlib.h available
to MSVC and any required DLLs on PATH.
Run the following from this directory with the Go CLI on PATH.

```sh
fairyc check --locked
fairyc ffi-check stream --header native/zlib_adapter.h
fairyc ffi-check main --header native/zlib_adapter.h
fairyc run
```

For a locked native run, use `fairyc lock --native` followed by
`fairyc run --locked` on the build host. The checked-in lock pins sources only.

The [adapter](native/zlib_adapter.c) compresses a small input, inflates it and
compares the decoded bytes with the original. Its test observer allows one
live stream. The [Fairy resource](src/stream.fy) adopts a nullable output
immediately. A successful open transfers one stream. Decode borrows it.
Cleanup calls the consuming adapter, which calls inflateEnd and frees the
stream allocation. Explicit close moves the resource into a short scope.

| Scenario | Result | Acquired | Ended |
| --- | ---: | ---: | ---: |
| Successful decode | 7 bytes | 1 | 1 |
| Allocator rejects inflateInit | -10 | 0 | 0 |
| Invalid compressed header | -20 | 1 | 1 |
| Return before decode | -30 | 1 | 1 |
| Explicit close | 7 bytes | 1 | 1 |

The adapter frees the outer allocation on failed initialization. The
observer checks the expected zlib errors, cleanup counts and absence of a
live stream after every case. The process exits with failure on a mismatch.
For the Go integration test set `FAIRYC_TEST_ZLIB=1` and run
`go test ./internal/cli -run '^TestZlibResource$'` at the repository root.
