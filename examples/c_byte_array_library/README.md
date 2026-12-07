# Calling Fairy C byte array records from C

Run from a copy of this example with Fairy C and a native C toolchain.

```sh
fairyc check
fairyc build-lib --release --locked --abi-byte-arrays --cmake --output build/digest.zip --export records::replace_kind=fairy_bytes_replace_kind --export records::wrap=fairy_bytes_wrap
```

Extract the ZIP and compile `consumer.c` with the generated header and archive.
The caller passes a three-byte identifier and a 32-byte digest by value, checks
the returned records, and verifies their size, alignment and offsets.
The [CMake consumer instructions](../../docs/abi/c-abi-v0.md#cmake-consumer-bundle)
show how to link through `FairyC::Exports`.
