use std.allocator as alloc

@test
worker() {
    total := large_sum() catch err {
        assert(false)
        return
    }
    assert(total == 16711935)
}

large_sum() -> usize fails u32 {
    pool := try alloc.fixed_pool(65537, 1)
    var bytes := try alloc.create_in(view pool, 65537)
    mem.fill(alloc.view_mut(edit bytes), 255)
    return thread.sum(alloc.view(view bytes))
}
