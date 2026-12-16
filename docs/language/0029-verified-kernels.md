# Verified kernels and native tools

## 2.30 — Fixed vector contracts

`fairyc capabilities --matrix --operation simd.compress --backend native --target x86_64-linux-gnu`
returns fairyc.capabilities/v3. The fixedSIMD entries list accepted logical
shapes by backend. Empty lists mean unavailable. CPU-specific instructions
still require the corresponding positive runtime guard. Shape support
does not guarantee a particular instruction or an installed toolchain.
