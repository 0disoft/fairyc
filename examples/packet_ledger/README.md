# Binary packet ledger

This program reads one binary order packet from standard input. Each record
contains a one-byte item ID, a one-byte quantity and a little-endian
16-bit unit price. The program adds each quantity multiplied by its price
and prints the total as one decimal line.

A packet begins with the ASCII bytes `FB`, version byte 1 and a one-byte record
count from 0 to 64. The records follow in strictly increasing order by nonzero
ID. Each quantity must be nonzero. The last byte is the sum of all preceding
bytes modulo 251.

| Result | Meaning |
| --- | --- |
| 0 or greater | Total price |
| -1 | Missing or invalid header or version |
| -2 | Invalid length or record count |
| -3 | Checksum mismatch |
| -4 | Invalid item ID or order |
| -5 | Zero quantity |

Packets longer than 261 bytes return `-2`, even with an invalid header.
Within that limit the parser verifies the header, size and checksum before
examining records. It checks ID and quantity for each record in input order. A reported packet
error prints its negative result and exits with status 0. An I/O error exits
with status 1.

From this directory with `fairyc` and the native toolchain on the path, run
the fixed parser cases and build the command.

```text
fairyc check --locked
fairyc test --locked
fairyc test --native --locked
fairyc test --native --release --locked
fairyc build --locked
```

Run `build/packet-ledger.exe` on Windows or `build/packet-ledger` on Linux
with binary data on standard input. The packet `464201010102020190` in hex
prints `516`.

## Randomized local regression

Run `fairyc prepare --all` and then `go run ./verify` from this directory.
Pass `--fairyc PATH` if `fairyc` is outside your executable search path.
The verifier builds both profiles with the locked manifest and compares
stdout against an independent packet decoder. It tests prefix truncation,
interior deletion, single-bit flips, multi-byte corruption, length changes,
checksum changes, re-checksummed mutations and random bytes.
Four fixed cases send a packet in timed chunks. They check the complete
result and EOF before the header, record or checksum is complete.

The default run checks 128 distinct inputs per profile. Add `--full` to
check 1,024. Both runs use seed `20261205`. Each process has eight seconds
to complete. A failure prints the profile, case and exact input bytes in hex.

## Debug a checksum mismatch

On Linux AMD64, build with the Go CLI and start GDB from this directory.
The five bytes below encode an empty ledger with an incorrect checksum.

```sh
fairyc build --debug --locked
printf '\106\102\001\000\000' > build/bad.bin
gdb -q ./build/packet-ledger
```

```gdb
break src/ledger.fy:8
run < build/bad.bin
bt
continue
```

The breakpoint stops on the checksum comparison. The next two frames
show the call from the parser at `src/ledger.fy:35` and its caller at
`src/main.fy:19`. Continuing prints `-3` and exits normally. GDB displays
generated function names such as `fy_fn_0`. Use source lines for breakpoints.
