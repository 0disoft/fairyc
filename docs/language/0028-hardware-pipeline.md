# Linux hardware pipeline (language 22)

## 2.20 — AArch64 native preview

Use `build --backend native --target aarch64-linux-gnu --release` with
Clang and aarch64-linux-gnu-gcc on Linux. Run the static image under
`build/aarch64-linux-gnu/` with qemu-aarch64. Set FAIRYC_ARM64=1 to
exercise cross execution in the CLI tests. The existing AAPCS64 classifier
limits C record boundaries to flat integer records up to 16 bytes.
Scalar floating point uses LLVM's target convention. Host CPU tuning is
unavailable on cross builds. Assembly inspection reports ARM registers.
