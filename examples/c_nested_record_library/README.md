# Calling nested Fairy C records from C

Run from a copy of this example with the Fairy C CLI and a native C toolchain.

```sh
fairyc check
fairyc build-lib --release --locked --abi-nested-records --cmake --output build/records.zip --export records::replace_words=fairy_nested_replace_words --export records::wrap=fairy_nested_wrap
```

Extract the ZIP and link its archive with `consumer.c` using the generated
`fairyc_exports.h`. The caller checks the size, alignment and offsets of
three records, then passes and returns them by value using integer
boundary values. See the [CMake consumer instructions](../../docs/abi/c-abi-v0.md#cmake-consumer-bundle)
for linking through `FairyC::Exports`.
