# Linux AMD64 C shared library preview

Use the Go CLI on Linux AMD64 with the native GNU toolchain. Select the
functions to publish with `--export`. The preview uses the scalar and flat
integer record boundary from [C ABI v1](c-abi-v0.md#c-static-library-abi-v1).
Use `--abi-records` for flat records. Static builds remain the default.
Add `--cmake` for a CMake import. C++23 headers and extended record ABIs
remain limited to static bundles.

```sh
fairyc check
fairyc build-lib --shared --locked --release --output build/shared.zip \
  --export selection::minimum=fairy_example_minimum \
  --export selection::keep_value=fairy_example_keep_value
fairyc verify-library build/shared.zip
```

The example uses the source in `examples/c_static_library`. Its shared bundle
contains `fairyc_exports.h`, `libfairyc_exports.so`, `fairyc_abi.json` and
`fairyc_verification.json`. The interface report uses the existing
`fairyc.c-static-library-abi/v1` identifier for the C signatures.
The receipt uses `fairyc.c-shared-library-verification/v1` and binds each
other member by SHA-256. It records the ELF SONAME and the `DT_NEEDED`
entries in loader order. Optional `--bundle-name` qualifies the generated names, with export
symbols still selected by `--export`.

The compiler builds position-independent code and publishes only the
requested functions as dynamic exports. The SONAME matches the packaged
filename. The library contains no embedded runtime search path. The offline
verifier checks the exported symbols and loader metadata without loading
the ELF. Supply `--expected-sha256` from a trusted source to bind the full ZIP.

Copy the example's `consumer.c` to the extracted directory and compile it
against the generated header:

```sh
cc -std=c11 consumer.c -L. -lfairyc_exports -Wl,-rpath,'$ORIGIN' -o consumer
./consumer
```

Move the consumer and `.so` together to keep this relative lookup working.
For runtime loading, pass an explicit library path to `dlopen` with
`RTLD_NOW | RTLD_LOCAL`, then use `dlsym` for the declared names and the
function types in the header. The destination host must supply compatible
versions of the recorded dynamic dependencies.

## CMake consumer

From `examples/c_static_library`, use CMake 3.25 or newer with a C compiler
targeting x86-64 Linux with glibc. The producer does not need CMake.

```sh
fairyc check
fairyc build-lib --shared --cmake --locked --release --output build/cmake.zip \
  --export selection::minimum=fairy_example_minimum \
  --export selection::keep_value=fairy_example_keep_value
fairyc verify-library build/cmake.zip
unzip build/cmake.zip -d build/bundle
cmake -S . -B build/client -DFairyC_DIR="$PWD/build/bundle"
cmake --build build/client
cmake --install build/client --prefix "$PWD/build/app"
./build/app/bin/consumer
```

In your own project, enable C and use these two lines after defining the
consumer target.

```cmake
find_package(FairyC CONFIG REQUIRED)
target_link_libraries(consumer PRIVATE FairyC::Exports)
```

`FairyCConfig.cmake` resolves the header and ELF relative to its own
directory. The imported shared target sets `IMPORTED_SONAME` and exposes
`FAIRYC_EXPORTED_SYMBOLS` and `FAIRYC_NEEDED` as lists. The latter preserves
ELF dependency order for deployment inspection. It adds no direct link
flags. With `--bundle-name sample`, use `FairyC_sample_DIR`,
`find_package(FairyC_sample CONFIG REQUIRED)` and `FairyC_sample::Exports`.

The [example project](../../examples/c_static_library/CMakeLists.txt)
installs the executable and imported library together with an executable
install RPATH of `$ORIGIN`. Move the entire installed directory together.
The host must still provide the runtime dependencies.

The additional `fairyc_library.json` uses `fairyc.cmake-shared-library-bundle/v1`.
It includes target, ABI, header, library, symbols, record flag and loader
metadata. The `fairyc.c-shared-library-verification/v2` receipt binds both
additional members by name and SHA-256. Verify the ZIP before extraction.
Use a trusted expected digest when receiving a bundle from another party.
