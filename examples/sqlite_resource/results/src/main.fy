@effects(console, filesystem)
extern C check_results() -> i32

@effects(console, filesystem)
main() -> i32 {
    return unsafe { check_results() }
}
