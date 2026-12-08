# C ABI v4 fixed integer array records

Run these commands in the example directory using a recent Fairy C build.

```text
fairyc check
fairyc build-lib --locked --abi-integer-arrays --verify-bundle --output build/records.zip --export records::replace_marker=fairy_words_replace_marker --export records::replace_flags=fairy_readings_replace_flags --export records::wrap=fairy_integer_arrays_wrap
```

Extract the header, archive and reports together. From the extraction directory,
compile a copy of `consumer.c` and link the archive on the matching native
target. Linux x86-64 with glibc uses the following command.

```sh
cc -std=c11 -Wall -Wextra -Werror consumer.c libfairyc_exports.a -o consumer
./consumer
```

From an x64 MSVC developer prompt on Windows, run the following.

```text
cl /nologo /std:c11 /W4 /WX /MT consumer.c fairyc_exports.lib /Fe:consumer.exe
consumer.exe
```

The caller checks layout and passes and returns records containing unsigned
16-bit and signed 32-bit arrays. Use `-std=c17` or `/std:c17` to run the same
check with a C17 caller. The verification receipt links the header, archive
and ABI report by their SHA-256 hashes.
