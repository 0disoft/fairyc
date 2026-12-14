add(part: edit []i32, delta: i32) {
    for i in 0..part.len {
        part[i] = part[i] + delta
    }
}

transform(data: edit []i32, pivot: usize) {
    parallel {
        spawn add(edit data[..pivot], 1)
        spawn add(edit data[pivot..], 2)
    }
}

sum(part: view []i32) -> i32 {
    var total := 0
    for item in part {
        total += item
    }
    return total
}

main() -> i32 {
    var data: [8]i32 = [0 repeat 8]
    var remaining := atomic.new(2)
    delta := 3
    transform(edit data[0..8], 4)
    parallel {
        spawn add(edit data[0..4], delta)
        spawn atomic.fetch_sub(edit remaining, 1, relaxed)
        spawn add(edit data[4..8], 4)
        spawn atomic.fetch_sub(edit remaining, 1, relaxed)
    }
    parallel {
        left := spawn sum(view data[0..4])
        right := spawn sum(view data[4..8])
    }
    assert(atomic.load(view remaining, acquire) == 0)
    assert(left == 16)
    assert(right == 24)
    return left + right - 40
}
