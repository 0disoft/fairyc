const Rounded: f32 = 16777217 as f32
static_assert(Rounded == 16777216.0)
static_assert((0.0 / 0.0) != 0.0)
static_assert(!((0.0 / 0.0) <= 0.0))
static_assert((1.0 / -0.0) < 0.0)
static_assert((-0.75 as u32) == 0)
static_assert(((2.5 * 4.0 - 0.25) as i32) == 9)

export div(a: f32, b: f32) -> f32 { return a / b }
export signed(x: f32) -> i32 { return x as i32 }
export unsigned(x: f32) -> u32 { return x as u32 }
export rounded(x: u32) -> f32 { return x as f32 }
export calc(x: f32, y: f32) -> f32 { return -x * y + 1.0 }
main() -> i32 {
    z: f32 = 0.0
    n := div(z, z)
    assert(n != n)
    assert(+z == z)
    neg: i32 = -16777217
    assert((neg as f32) == -16777216.0)
    assert(!(n < z))
    assert(div(1.0, -z) < z)
    assert(div(1.0, z) > z)
    assert(calc(2.0, 3.0) == -5.0)
    assert(rounded(16777217) == 16777216.0)
    assert(rounded(16777217) == Rounded)
    assert(signed(-2147483648.0) == -2147483648)
    assert(unsigned(4294967040.0) == 4294967040)
    assert(signed(2147483520.0) == 2147483520)
    assert(calc(1.0000001192092896, 0.9999999403953552) == 0.0)
    assert(rounded(16777219) == 16777220.0)
    assert(unsigned(-0.75) == 0)
    assert(signed(-2.75) == -2)
    return signed(44.0 - 2.0)
}
