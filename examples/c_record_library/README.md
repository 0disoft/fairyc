# C static library with record exports

Run these commands from this directory with the Go Stage 0 compiler. The
first check creates the lock. Repeat the same locked build with `--release`
and a new output path to compare optimized code.

```text
fairyc check
fairyc build-lib --locked --abi-records --output build/records.zip --export records::swap=fairy_record_swap --export records::words=fairy_record_words --export records::update=fairy_record_update --export records::signed_value=fairy_record_signed_value --export records::identity=fairy_record_identity
```

Extract both files from the ZIP to this directory. On x86-64 Linux GNU,
compile and link the independent caller with GCC or Clang.

```bash
gcc -std=c11 -Wall -Wextra -Werror consumer.c libfairyc_exports.a -o consumer
./consumer
```

On x86-64 Windows, use an x64 Native Tools command prompt for MSVC.

```bat
cl /nologo /std:c11 /W4 /WX /MT consumer.c fairyc_exports.lib /Fe:consumer.exe
consumer.exe
```

The consumer checks layout and calls with 8-, 16- and 24-byte records
and prints `C ABI record consumer passed`.
See the [C ABI contract](../../docs/abi/c-abi-v0.md#opt-in-record-exports)
for the admitted types.
