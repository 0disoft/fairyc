use search as scan
@ffi_unchecked
extern C chunk() -> *u8
extern C read_chunk() -> usize
extern C report_counts(lines: usize, hits: usize) -> i32
main() -> i32 {
    var state := scan.start()
    var block: [16]u8 = [0 repeat 16]
    for true {
        size := unsafe { read_chunk() }
        if size == 0 { break }
        assert(size <= 16)
        unsafe {
            p := chunk()
            for i in 0..size { block[i] = p[i] }
        }
        data: view []u8 = view block
        state = scan.feed(state, data[..size])
    }
    final := scan.finish(state)
    return unsafe { report_counts(final.lines, final.matches) }
}
