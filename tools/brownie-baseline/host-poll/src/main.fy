extern C bc5_expired(until: i64) -> u32
extern C bc5_stopped() -> u32

export due(ticks: usize) -> bool {
    return ticks % 16 == 0
}

export poll(ticks: usize, until: i64) -> bool {
    return due(ticks) && (unsafe { bc5_expired(until) } != 0 || unsafe { bc5_stopped() } != 0)
}

main() -> i32 { return 0 }
