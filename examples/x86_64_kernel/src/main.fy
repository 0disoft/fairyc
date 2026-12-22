extern C board_protect() -> i32

main() -> i32 {
    assert(unsafe { board_protect() } == 42)
    return 0
}
