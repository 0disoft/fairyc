module image;

@ffi_out_owned_success(output)
unsafe extern C fn i32 image_open(i32 scenario, ptr mut ptr mut void output);
@ffi_borrow(handle)
unsafe extern C fn i32 image_width(ptr mut void handle);
@ffi_consume(handle)
unsafe extern C fn i32 image_close(ptr mut void handle);

pub resource Writer {
    ptr mut void handle;
    cleanup {
        if (this.handle != null) {
            let i32 _ = unsafe { image_close(this.handle) };
        }
    }
}

pub fn Result<Writer, i32> open(i32 scenario) {
    var ptr mut void raw = null;
    let i32 status = unsafe { image_open(scenario, ref mut raw as ptr mut ptr mut void) };
    if (status != 0) { return .err(10); }
    let Writer owner = Writer { .handle = raw };
    return .ok(owner);
}

pub fn i32 width(ref Writer owner) { return unsafe { image_width(owner.handle) }; }
pub fn i32 finish(Writer owner) { return width(ref owner); }
