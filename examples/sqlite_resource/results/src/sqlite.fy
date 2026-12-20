@effects(filesystem)
@ffi_release(demo_close)
@ffi_out_owned(output)
extern C demo_open(scenario: i32, output: **void) -> i32
@effects(filesystem)
@ffi_consume_success(handle)
extern C demo_close(handle: *void) -> i32
@effects(filesystem)
@ffi_borrow(database)
@ffi_release(demo_finalize)
@ffi_out_owned_success(output)
extern C demo_prepare(database: *void, scenario: i32, output: **void) -> i32
@effects(filesystem)
@ffi_borrow(statement)
@ffi_borrow(output)
extern C demo_step(statement: *void, output: *i32) -> i32
@effects(filesystem)
@ffi_consume(statement)
extern C demo_finalize(statement: *void) -> i32
