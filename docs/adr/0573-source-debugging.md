# ADR 0573 – Source lines in Linux AMD64 development builds

Use the loaded workspace snapshot and the same package instance keys
as native traps. Index line starts once per local file. Map each MIR
operation and terminator to its starting line, repeating C11 `#line`
directives across multi-line expansions. Fall back to generated locations
for missing spans and sources outside the workspace.

Route opt-in builds through the partition driver even for small programs.
Compile with debug information and frame pointers, remap the temporary
build directory to `.` and bypass generated object reuse. The target
continues to use generated C DWARF. No separate debug database or custom
debugger is required.

[CLI contract](../cli/command-contract.md#stable-workspace-build-v1)
