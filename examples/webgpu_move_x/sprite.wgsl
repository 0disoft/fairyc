// One signed (x, y, width, height) record per instance, in pixel coordinates.
@vertex
fn vertex(@builtin(vertex_index) index: u32, @location(0) rect: vec4<i32>) -> @builtin(position) vec4<f32> {
    let corners = array(
        vec2f(0, 0), vec2f(1, 0), vec2f(0, 1),
        vec2f(0, 1), vec2f(1, 0), vec2f(1, 1)
    );
    let pixel = vec2f(rect.xy) + corners[index] * vec2f(rect.zw);
    return vec4f(pixel * vec2f(2.0 / 64.0, -2.0 / 64.0) + vec2f(-1, 1), 0, 1);
}

@fragment
fn fragment() -> @location(0) vec4f {
    return vec4f(1);
}
