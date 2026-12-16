use std.matcher as matcher
use std.search as fast

export struct Scan {
    lines: usize
    matches: usize
    found: bool
    pending: bool
}

export start() -> Scan {
    return Scan{lines: 0, matches: 0, found: false, pending: false}
}

// Carry the current line and partial match across reads.
export feed(previous: Scan, m: edit matcher.Matcher, chunk: view []u8) -> Scan {
    var state: Scan = previous
    var index: usize = 0
    for index < chunk.len {
        end := index + fast.find(chunk[index..chunk.len], 10)
        if end > index {
            state.pending = true
            if !state.found { state.found = matcher.feed(m, chunk[index..end]) != 0 }
        }
        if end == chunk.len { break }
        state.lines += 1
        if state.found { state.matches += 1 }
        matcher.reset(m)
        state.found = false
        state.pending = false
        index = end + 1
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
