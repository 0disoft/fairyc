extern C sinf(x: f32) -> f32
extern C cosf(x: f32) -> f32
extern C sqrtf(x: f32) -> f32
extern C atan2f(y: f32, x: f32) -> f32

export sine(angle: f32) -> f32 { return unsafe { sinf(angle) } }
export cosine(angle: f32) -> f32 { return unsafe { cosf(angle) } }
export distance(x: f32, y: f32) -> f32 { return unsafe { sqrtf(x * x + y * y) } }
export bearing(x: f32, y: f32) -> f32 { return unsafe { atan2f(y, x) } }

pixel(x: f32) -> i32 {
    whole := x as i32
    fraction := x - (whole as f32)
    if fraction >= 0.5 { return whole + 1 }
    if fraction <= -0.5 { return whole - 1 }
    return whole
}

export screen_x(x: f32, y: f32, angle: f32, origin: f32) -> i32 {
    return pixel(x * cosine(angle) - y * sine(angle) + origin)
}

export screen_y(x: f32, y: f32, angle: f32, origin: f32, height: f32) -> i32 {
    return pixel(x * sine(angle) + y * cosine(angle) + origin - height)
}
