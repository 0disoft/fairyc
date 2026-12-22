# Linux amd64 consumer rehearsal

The producer runs `sh tools/consumer-v4/package.sh /absolute/new/path` on
a clean revision. Deliver fairyc-consumer-linux-amd64.tar.gz and convey
its SHA-256 independently. This is an unsigned development kit. It
contains the CLI, LSP, compiled boot probe, examples and checks. Never
substitute individual bindings, probes or compilers between kits.

The consumer verifies the archive against that digest, extracts into
an empty directory and runs from its root with no checkout, Go toolchain
or Git required. Use Node 26, GCC, unzip and GNU coreutils. Set NODE_PATH
to a location containing Playwright. External inputs are trusted local
tools and SDKs. Use absolute paths.

* Linux pool and diagnostics run independently. The LSP process reads
  the same source as check --json. Compare E7103 byte spans and the
  execution path from effects --json, then check valid controls.
* Chrome requires a graphical session, hardware WebGPU, Emscripten
  3.1.69, BROWNIE pointing at the Brownie web SDK and BROWNIE_SHA256
  pinning its build.json from a trusted source. Every served SDK asset
  must match the manifest. The browser opens briefly with experimental
  Vulkan enabled and serves only the allowlisted files on loopback.
  Two actual movement batches feed language 24 frame workers, FGP1
  instance data and WebGPU readback displayed on a canvas. Test rule
  overflow and frame rejection without publishing either failure.
* DAWN points at the Linux Dawn SDK with include and lib64. This lane
  replays the final committed packet through Vulkan. It depends on the
  browser run and cannot qualify a native game loop.
* QEMU RV64 needs Clang, ld.lld, llvm-objdump, qemu-system-riscv64
  and OPENSBI pointing at generic fw_dynamic.bin. x86 requires
  qemu-system-x86_64, xorriso, BIOS pointing at SeaBIOS and LIMINE
  pointing at the v12.12.0 binary directory. Set QEMU_DATA if needed.
  The polling sample repeats 100 times per mode. Interrupt and page
  fault probes are short checks. Timings are emulated ticks.

```sh
sha256sum --strict --check SHA256SUMS
node tools/consumer-v4/run.mjs /absolute/new/results
```

Archive report.json together with the output tree and exact kit.
Failure of a requested lane exits nonzero after recording other lanes.
A missing optional input yields not-run. A zero exit is only a local
smoke result. Do not promote the development kit based on this report.
Independent developer reproduction, physical board traces, Windows,
private model trials and full performance campaigns need separate
evidence. On regression, restore the entire last verified kit with its
matching external SDKs. Keep the failed report for comparison.
