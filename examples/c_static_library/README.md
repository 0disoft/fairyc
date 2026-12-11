# Calling a Fairy static library from C

Build this workspace from its own directory. The first example creates a lock
if needed. Use `--locked` on subsequent builds to verify that lock, or
`--release` to request the optimized profile.

```text
fairyc build-lib --output build/selection.zip --export selection::minimum=fairy_example_minimum --export selection::keep_value=fairy_example_keep_value
```

On Linux GNU x86-64, extract the bundle and link with GCC or Clang.

```sh
unzip build/selection.zip -d build/selection
cc -std=c11 -Ibuild/selection consumer.c build/selection/libfairyc_exports.a -o build/consumer
./build/consumer
```

On Windows use an x64 MSVC developer shell. Run the following in PowerShell.

```powershell
Expand-Archive build/selection.zip build/selection
cl /nologo /std:c11 /MT /Ibuild/selection consumer.c build/selection/fairyc_exports.lib /Fo:build/consumer.obj /Fe:build/consumer.exe
./build/consumer.exe
```

Both executable runs print `C ABI v1 consumer passed`.
See the [ABI contract](../../docs/abi/c-abi-v0.md#c-static-library-abi-v1)
for the admitted types and functions.

On Linux AMD64 the same consumer can use the [shared CMake bundle](../../docs/abi/linux-amd64-shared-preview.md#cmake-consumer).
The supplied CMake project installs the executable alongside the shared
library so you can move the installation together.
