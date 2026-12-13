use std.allocator as alloc

@packed
struct Header {
    code: u16
    size: u32
}

@layout(C)
struct NativeHeader {
    code: u16
    size: u32
}

@align(64)
struct Counter {
    value: i32
}

export probe() -> i32 fails u32 {
    header := Header { code: 65535, size: 16 }
    assert(header.size == 16)
    pool := try alloc.fixed_pool(64, 2)
    var bytes := try alloc.create_in(view pool, 16)
    var values := alloc.empty_in@[i32](view pool)
    mem.fill(alloc.view_mut(edit bytes), 7)
    assert(alloc.view(view bytes)[0] == 7)
    counter := Counter { value: 42 }
    assert(alloc.push@[i32](edit values, counter.value).is_ok)
    return *alloc.at@[i32](view values, 0)
}

export check_memory() -> i32 {
    var value: u32 = 0
    unsafe {
        address := edit value as *u32
        mem.volatile_write@[u32](address, 42)
        assert(mem.volatile_read@[u32](address) == 42)
    }
    return 0
}

main() -> i32 {
    value := probe() catch err {
        return 1
    }
    assert(value == 42)
    return check_memory()
}
