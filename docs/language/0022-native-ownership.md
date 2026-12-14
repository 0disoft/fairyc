# Native ownership and tagged values (2.14 development)

Linux x86-64 and RV64 support private resource values, enum payloads,
`option` and `result` in the LLVM preview. Language 22 syntax and the
external C calling convention are unchanged. Use an integer or pointer
adapter for the C boundary. The private discriminant and payload slots
are not a C union, a persistent format or an exported ABI. C-backed enums
and recursive by-value layouts are unsupported.

The front end checks ownership on both branches. The native backend follows
verified MIR cleanup instructions. Initialization activates the local,
moving or consuming it cancels its obligation, and a drop clears it before
calling the destructor. The parent destructor runs before its nested resource
fields, which are destroyed in reverse declaration order. A propagated error
cleans up the locals live at the propagation site. Traps are not unwinding.

## Compare SQLite on Linux x86-64

With SQLite development headers, the link library and Clang installed,
run from the repository root in a fresh output directory.

```sh
python3 examples/language22.py sqlite_resource /tmp/fairy-sqlite22
cd /tmp/fairy-sqlite22
fairyc prepare --all
fairyc build --locked --release
./build/sqlite-resource > c.out
fairyc build --locked --release --backend native --cache
./build/sqlite-resource > native.out
diff -u c.out native.out
fairyc explain ownership src/main.fy:12 --paths --json
fairyc ffi-check sqlite --header native/sqlite_adapter.h --ownership-report --json
```

The adapter checks seven outcomes and counts closes and finalizations.
A matching trace does not prove the external library. For example, a
conditional close whose status is ignored can still have partial evidence.

## Evidence boundaries

Private, non-generic wrappers consisting of a single forwarded call can
inherit the declared ownership slots across a chain of wrappers. Parameters
must be forwarded unchanged in order. Ownership comparisons use the
underlying C consumer. A proven loop guard can exclude the zero-iteration
path. Changing an obligation on a back edge remains conservative.
For a conditional release, an immediate test of the immutable status can
prove that the fallback consumes exactly on failure.

The optional `cleanupExits` array shows ordered MIR obligations and direct
parent names where available. Follow the parent bindings for deeper chains.
A recorded drop describes compiler control flow and does not establish
that a C function succeeded.
