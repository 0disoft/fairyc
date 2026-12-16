use std.search as fast

export struct Scan {
    lines: usize
    matches: usize
    matched: usize
    found: bool
    pending: bool
}

export start() -> Scan {
    return Scan{lines: 0, matches: 0, matched: 0, found: false, pending: false}
}

// Carry the current line and partial match across reads.
export feed(previous: Scan, chunk: view []u8) -> Scan {
    var state: Scan = previous
    needle: [5]u8 = [101, 114, 114, 111, 114] // error
    var index: usize = 0
    for (index < chunk.len) {
        if (state.matched == 0 || state.found) {
            skip := if (state.found) { fast.find(chunk[index..chunk.len], 10) } else { fast.either(chunk[index..chunk.len], 101, 10) }
            if (skip > 0) {
                state.pending = true
                index += skip
                if (index == chunk.len) { break }
            }
        }
        byte: u8 = chunk[index]
        if (byte == 10) {
            state.lines += 1
            if (state.found) { state.matches += 1 }
            state.matched = 0
            state.found = false
            state.pending = false
        } else {
            state.pending = true
            if (!state.found) {
                if (byte == needle[state.matched]) {
                    state.matched += 1
                } else {
                    state.matched = if (byte == 101) { 1 } else { 0 }
                }
                state.found = state.matched == 5
            }
        }
        index += 1
    }
    return state
}

export finish(previous: Scan) -> Scan {
    var state: Scan = previous
    if (state.pending) {
        state.lines += 1
        if (state.found) { state.matches += 1 }
        state.pending = false
    }
    return state
}
