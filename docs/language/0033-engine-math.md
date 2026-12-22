# Engine math and strict batch SIMD

The optional [std.engine](../../internal/sdkstdlib/namefirst/optional/std/engine.fy)
module is selected by import. Its Vec3, Affine3, Aabb, Plane, Frustum
and Particle values are ordinary Fairy records. The API uses f32 throughout.

- dot and advance evaluate ordered dot products and p + v * dt.
- transform uses three row dot products plus translation. compose(outer,
  inner) multiplies the linear parts and transforms the inner translation.
  Rounding the composed matrix can differ from applying two transforms.
- transform_bounds selects the low and high support corners separately
  for each matrix row. Supply finite, ordered bounds. Reflection and
  shear are supported.
- visible uses six inward-facing plane inequalities. A box touching a
  plane is retained. This conservative rejection test can retain boxes
  outside a frustum corner.
- integrate uses semi-implicit Euler with constant acceleration per step.

## Selection

The experimental batch C emitter recognizes independent rows in verified
MIR. It requires SoA, one straight-line block, scalar f32 field reads,
copies, literals and ordered arithmetic, a literal zero u32 status and
only f32 payload results. Unsupported rows retain scalar evaluation.
No checked integer arithmetic is replaced by SIMD wrap. Branches, calls,
casts, indexing and fallible results stay ordered so the first failure
remains observable. In particular the general SDK frustum routine stays
scalar. Lane groups of four access contiguous columns by memcpy without
assuming aligned host spans. Remaining rows use the original scalar code.

Linux x86-64 SoA emission selects the SSE2 candidate by default. Other
targets default to scalar. Use `--simd128` to request a candidate and
`--scalar` to force the reference. These flags are mutually exclusive.
This selection is specific to emit-batch. Native LLVM CPU dispatch and
the older frame profiles are unchanged.

The [binary32 contract](../adr/0605-f32-arithmetic.md) applies per lane.
Use round-to-nearest ties-to-even with subnormals enabled. No implicit
FMA, reassociation, fast math or relaxed SIMD. NaN payloads and GPU-wide
bit identity are unspecified. Prefer checked integers or a specified
fixed-point representation for deterministic simulation replay.
See the [example and measurements](../../examples/engine_math/README.md).
