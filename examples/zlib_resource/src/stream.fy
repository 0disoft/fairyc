module stream;

@ffi_out_owned_success(output)
unsafe extern C fn i32 stream_open(i32 scenario, ptr mut ptr mut void output);
@ffi_borrow(handle)
@ffi_borrow(size)
unsafe extern C fn i32 stream_decode(ptr mut void handle, i32 scenario, ptr mut i32 size);
@ffi_consume(handle)
unsafe extern C fn i32 stream_end(ptr mut void handle);

pub resource Stream {
    ptr mut void handle;
    cleanup {
        if (this.handle != null) {
            let i32 _ = unsafe { stream_end(this.handle) };
        }
    }
}

pub fn Result<Stream, i32> open(i32 scenario) {
    var ptr mut void raw = null;
    let i32 status = unsafe { stream_open(scenario, ref mut raw as ptr mut ptr mut void) };
    let Stream owner = Stream { .handle = raw };
    if (status != 0 || owner.handle == null) { return .err(10); }
    return .ok(owner);
}

pub fn Result<i32, i32> decode(ref Stream owner, i32 scenario) {
    var i32 size = 0;
    let i32 status = unsafe { stream_decode(owner.handle, scenario, ref mut size as ptr mut i32) };
    if (status != 0) { return .err(20); }
    return .ok(size);
}

pub fn void close(Stream owner) {}
