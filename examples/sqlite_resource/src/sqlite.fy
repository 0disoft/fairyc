module sqlite;

@effects(filesystem)
@ffi_out_owned(output)
unsafe extern C fn i32 demo_open(i32 scenario, ptr mut ptr mut void output);
@effects(filesystem)
@ffi_consume_success(handle)
unsafe extern C fn i32 demo_close(ptr mut void handle);
@effects(filesystem)
@ffi_borrow(database)
@ffi_out_owned_success(output)
unsafe extern C fn i32 demo_prepare(ptr mut void database, i32 scenario, ptr mut ptr mut void output);
@effects(filesystem)
@ffi_borrow(statement)
@ffi_borrow(output)
unsafe extern C fn i32 demo_step(ptr mut void statement, ptr mut i32 output);
@effects(filesystem)
@ffi_consume(statement)
unsafe extern C fn i32 demo_finalize(ptr mut void statement);

@effects(filesystem)
pub resource Database {
    ptr mut void handle;

    cleanup {
        if (this.handle != null) {
            let i32 _ = unsafe { demo_close(this.handle) };
        }
    }
}

@effects(filesystem)
pub resource Statement {
    ptr mut void handle;

    cleanup {
        if (this.handle != null) {
            let i32 _ = unsafe { demo_finalize(this.handle) };
        }
    }
}

@effects(filesystem)
pub fn Result<Database, i32> open(i32 scenario) {
    var ptr mut void raw = null;
    let i32 status = unsafe { demo_open(scenario, ref mut raw as ptr mut ptr mut void) };
    // SQLite can return a valid handle even when opening fails.
    let Database db = Database { .handle = raw };
    if (status != 0 || db.handle == null) { return .err(10); }
    return .ok(db);
}

@depends_on(db)
@effects(filesystem)
pub fn Result<Statement, i32> prepare(ref Database db, i32 scenario) {
    var ptr mut void raw = null;
    let i32 status = unsafe { demo_prepare(db.handle, scenario, ref mut raw as ptr mut ptr mut void) };
    let Statement statement = Statement { .handle = raw };
    if (status != 0 || statement.handle == null) { return .err(20); }
    return .ok(statement);
}

@effects(filesystem)
pub fn Result<i32, i32> query(ref Database db, i32 scenario) {
    let Statement statement = prepare(db, scenario)?;
    if (scenario == 5) { return .err(40); }
    var i32 value = 0;
    let i32 step = unsafe { demo_step(statement.handle, ref mut value as ptr mut i32) };
    if (step != 0) { return .err(30); }
    return .ok(value);
}

// Consuming the owner ends its lifetime here. The same cleanup handles
// explicit close and automatic scope exit.
@effects(filesystem)
pub fn void close(Database db) {}
