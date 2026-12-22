// Appended to webgpu_move_x/sprite.wgsl. A vec3 array has a 16-byte stride.
struct Params {
    tint: vec3f,
    alpha: f32,
}
@group(0) @binding(0) var<storage, read> palette: array<vec3f, 2>;
@group(0) @binding(1) var<uniform> params: Params;

@fragment
fn shaded() -> @location(0) vec4f {
    return vec4f(palette[1] * params.tint, params.alpha);
}
