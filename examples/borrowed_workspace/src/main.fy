use std.scratch as scratch

// One eight-byte cell. The caller retains all storage.
export publish(input: view []u8, cell: edit []u8, sites: edit []u8, lengths: edit []u8, present: edit []u8, stack: edit []u8) -> bool {
    if input.len != 8 || cell.len < 8 || sites.len < 1 || lengths.len < 1 || present.len < 1 || stack.len < 1 {
        return false
    }
    for i in 0..8 {
        cell[i] = input[i]
    }
    sites[0] = 0
    lengths[0] = 8
    present[0] = 1
    stack[0] = 0
    return true
}

// Keep partial data in a caller-owned buffer across calls.
append(input: view []u8, pending: edit []u8, used: usize) -> usize {
    if used > pending.len || input.len > pending.len - used { return 0 }
    for i in 0..input.len { pending[used + i] = input[i] }
    return input.len
}

main() -> i32 {
    var packet: [8]u8 = [1,2,3,4,5,6,7,8]
    var pending: [8]u8 = [0 repeat 8]
    var arena: [18]u8 = [99 repeat 18]
    var sites: [1]u8 = [99]
    var lengths: [1]u8 = [99]
    var present: [1]u8 = [0]
    var stack: [1]u8 = [99]
    n := append(view packet[0..3], edit pending, 0)
    assert(n == 3)
    packet[0] = 42
    assert(append(view packet[3..8], edit pending, n) == 5)
    packet[7] = 43
    end := 1 + size_of(usize) + 8
    assert(scratch.reset(edit arena[1..end - 1]))
    assert(scratch.reserve(edit arena[1..end - 1], 8, 1).len == 0)
    assert(scratch.used(view arena[1..end - 1]) == size_of(usize))
    assert(scratch.reset(edit arena[1..end]))
    out := scratch.reserve(edit arena[1..end], 8, 1)
    assert(out.len == 8)
    assert(!publish(view pending, out, edit sites, edit lengths, edit present[0..0], edit stack))
    assert(!publish(view pending, out[0..7], edit sites, edit lengths, edit present, edit stack))
    assert(out[0] == 99 && sites[0] == 99 && lengths[0] == 99 && present[0] == 0 && stack[0] == 99)
    assert(publish(view pending, out, edit sites, edit lengths, edit present, edit stack))
    assert(out[0] == 1 && out[7] == 8)
    assert(sites[0] == 0 && lengths[0] == 8 && present[0] == 1 && stack[0] == 0)
    assert(scratch.reset(edit arena[1..end]))
    assert(arena[0] == 99 && arena[end - 1] == 8 && arena[end] == 99)
    return 0
}
