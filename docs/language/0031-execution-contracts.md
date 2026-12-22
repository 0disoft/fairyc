# Language 24 execution contracts

Fairy C 4.0 development builds offer language 24 through
`fairyc new demo --uid example.demo --template v4`. The default console
template remains language 23. Both use SDK 2.2.0, the existing name-first
grammar and [checked ownership](0030-public-boundaries.md). No new keyword,
C calling convention or browser frame format is required.

## Entry points

See the [runnable example](../../examples/execution_contracts/src/main.fy)
and its [manifest](../../examples/execution_contracts/fairy.toml).
Run `fairyc check`, `fairyc effects --json` and `fairyc run` in that directory.
The timer probe writes to ordinary memory. It does not install an interrupt
handler.

Declare a nonempty execution table in fairy.toml to constrain particular
functions. Use the exact module path and a non-generic export or main.
Unknown names and profiles fail before lowering.

```toml
[execution]
"main::move_axis" = "frame.update"
"main::timer" = "kernel.irq"
```

The [existing effects](0008-effects-and-capabilities-v0.md) retain their
authority checks. Language 24 adds four possible costs to @effects.

| Name | Upper bound |
| --- | --- |
| alloc | May acquire, resize or release dynamic storage |
| wait | May wait, including a structured parallel join |
| device | Observable device access, conservatively including volatile reads and writes |
| submit | May submit asynchronous work |

Public functions and resource cleanup bodies must declare the new costs
they may incur. Omission gives an empty bound for those four costs.
Private helpers propagate their reachable costs. A declared effect
remains part of the bound even if a particular body does less. Existing
host authorities still require declarations on each caller.

| Entry | Allowed new costs | Other constraints |
| --- | --- | --- |
| frame.update | none | No external authority or unknown operation |
| frame.submit | submit | No external authority or unknown operation |
| kernel.irq | device | Also rejects reachable recursion and explicit floating-point or vector MIR operations |

Specifying an entry does not grant a cost. For example the timer export
also declares `@effects(device)`. Unknown operations include unverified
foreign calls, assembly, callback creation and indirect closure calls.
An ordinary host can still use existing unsafe boundaries. An annotation
cannot certify the implementation of external code. This version provides
no trusted external object allowlist. The submit effect reserves an
interface contract, not a GPU implementation.

## Diagnostics and limits

The compiler propagates costs over lowered calls and scheduled drops,
including nested resources and error exits. It follows reachable function
bodies conservatively across branches, even when optimization might erase
a call. Heap-backed region placement and reset count as alloc. Known
heap runtime symbols add alloc without clearing unknown. Other foreign
symbols remain unknown even when the compiler cannot classify their cost.

E7103 reports a rejected bound or profile. Review the path with
`fairyc effects --json` before moving a cost out of an entry. For example,
creating a std.bytes buffer in a helper may schedule a release through
the buffer's drop code. Preallocate and lend storage instead. The report
uses build-local function names. It does not authorize an automatic
effect expansion or an unsafe edit.
For source locations use `fairyc effects --json --trace`. The primary
span remains the rejected entry. Related roles identify a call site
(`execution-call`), scheduled cleanup (`execution-drop`), an indirect
call with unknown cost (`execution-indirect`) or a local cost or declared
bound (`execution-origin`). A recursive witness ends at the first repeated
function. This is one conservative path. The compiler does not infer an
indirect target or relax the execution contract. Editors that advertise
diagnostic related information receive navigable locations in UTF-16
coordinates for available sources. Other editors retain the message.

The MIR verifier repeats the check. Public interface hashes include the
execution profile and declared bounds. Programs carrying profiles use
`fairyc-mir-execution/1`. The legacy package body cache and partial editor
recheck fall back to source analysis on language 24. A valid lock is still
required for locked operations. These checks do not certify latency,
compiler-generated machine instructions, hidden linker helpers, absence of
all physical allocations, device ordering or a hardware interrupt ABI.
Use disassembly and target-specific tests before making such claims.

## Migration

Run `fairyc migrate --from 3 --to 4 --check --json` on a local language
23 workspace. A ready plan reports differences to apply and returns the
formatting-difference status. Review any rejection on a separate copy.
The write command `fairyc migrate --from 3 --to 4 --write` verifies staged
sources, compares signatures and cleanup, updates manifests and lock, and
keeps originals in .fairyc-v3-backup. It does not add effects or profiles.
Run `fairyc prepare --all` and repeat checks. To revert, restore the
original sources, manifests and lock together from the backup, removing a newly
created lock if none existed. Use the original language 23 toolchain.

For a separately approved public effect change, follow the [effect plan workflow](../cli/stable-cli-contract-v0.md#language-24-execution-preview).
