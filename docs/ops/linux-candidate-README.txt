Fairy C - Linux GNU AMD64

The archive contains the unsigned Go Stage 0 compiler, language server and
license notices. Verify the adjacent archive checksum, then extract into a new
directory and verify the included files from that directory.

    sha256sum --check fairyc-linux-amd64-candidate.tar.gz.sha256
    mkdir fairyc-linux
    tar -xzf fairyc-linux-amd64-candidate.tar.gz -C fairyc-linux
    (cd fairyc-linux && sha256sum --check SHA256SUMS.txt)

The prebuilt compiler and language server run without Go, Node.js or Bun.
Native Fairy C builds need GNU Linux AMD64, glibc 2.39 or later, GCC 13 or
Clang 18 or later, and the corresponding C headers and linker tools.
The local reference environment is Ubuntu 24.04 AMD64.

Keep the absolute compiler path and run the starter from an empty directory.

    fairyc="$PWD/fairyc-linux/fairyc"
    cd "$(mktemp -d)"
    "$fairyc" --release-version
    "$fairyc" doctor
    "$fairyc" new hello-fairy --uid example.hello-fairy
    cd hello-fairy
    "$fairyc" lock
    "$fairyc" lock --native
    "$fairyc" lock --native --release
    "$fairyc" check --locked
    "$fairyc" test --native --locked
    "$fairyc" build --release --locked
    ./build/hello-fairy
    "$fairyc" run --locked

The starter has one passing test. Its executable returns zero with no output.
For an existing project, use check --locked to verify the pinned SDK.
Prepare native locks with GCC for each build profile before locked builds and runs.

Configure your editor to use the extracted fairyc-lsp executable. Keep the
included license files with the binaries when redistributing them.
