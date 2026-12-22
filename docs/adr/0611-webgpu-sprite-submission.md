# 0611. Shared WebGPU sprite submission

Status: experimental. The default JS frame renderer and its v1/v2 build
contracts remain available. This opt-in profile compiles a static CPU
scene for replay by two hosts. It does not expose device pointers to Fairy
code, add shader syntax or require Dawn to build the compiler.

## Source and packet

The language 24 root main::encode has execution profile frame.submit,
takes no arguments and returns a fixed i32 array. It calls main::submit
at one direct call site. That function declares the submit effect and
takes one resource by value. The standard move checker rejects reusing the
same encoder. Verified MIR runs with interpreter budgets and cancellation.
The command compiler also validates the returned list before publishing
`build/webgpu/scene.bin`. A packet can be replayed with a fresh GPU encoder.
It is distinct from the consumed Fairy resource and a single-use GPU
command buffer.

The source array has this closed command order. Integers are i32 words.

| Opcode | Payload |
| --- | --- |
| 1 | Positive N and N signed x, y, width, height records |
| 2 | Width 64, height 64, RGBA8Unorm |
| 3 | No operands. Select the shared sprite pipeline |
| 4 | R, G, B components in 0 through 255 |
| 5 | First instance and positive count, within N. One or more draws |
| 6 | No operands. Exactly one final submit |

The wire format starts with ASCII FGP1 followed by little-endian words.
The compiler expands only the three color operands of opcode 4. It writes
32 storage bytes and 16 uniform bytes according to the layout below.
Hosts validate the order, size, draw bounds and final submit before
encoding anything. N is capped at 65536 on the wire. The fixed-array
limit of 4096 source words further bounds this compiler path to 1020
instances for a single draw. Bindings and dimensions are fixed for this
profile. Other packet versions and unknown commands fail closed.

## Shader data

[WGSL layout](../../internal/layout/wgsl.go) handles 32-bit scalars,
vectors and fixed arrays in the portable subset of the
[WGSL alignment rules](https://www.w3.org/TR/WGSL/#alignment-and-size).
vec3f has size 12, alignment 16. The storage palette occupies two vec3f
slots with stride 16. The first is zero and the second contains normalized
RGB with zero padding. The uniform block holds white tint at offset 0
and alpha 1 at offset 12. Small-element uniform arrays require 16-byte
slots and a matching padded WGSL declaration. No C aggregate is copied
as a shader struct. The original sprite vertex entry consumes a separate
16-byte sint32x4 instance stream. The new shaded entry uses both bindings.

## Ownership and completion

Each attachment has a device identity and generation. Each submission
has a monotonic serial and owns its buffers, texture and readback state.
The hosts may reuse CPU input once writeBuffer has copied it. They retain
submitted resources until queue completion and, for capture, map settlement.
A mapping error still requires draining the queue. No per-draw CPU wait
is required. The verification hosts wait at observation and teardown.
The JS host permits three in-flight submissions per attached generation.
Only a current ticket may publish pixels. A retired generation drains
without publishing. Recovery explicitly attaches a replacement device,
recreates its pipeline and uploads a retained CPU scene on a new submit.
The hosts use the [WebGPU queue contract](https://www.w3.org/TR/webgpu/#gpu-queue).

See [reproduction and platform scope](../../examples/webgpu_submit/README.md).
