@effects(filesystem)
@ffi_out_owned(output)
extern C demo_open(scenario: i32, output: **void) -> i32
@effects(filesystem)
@ffi_consume_success(handle)
extern C demo_close(handle: *void) -> i32
@effects(filesystem)
@ffi_borrow(database)
@ffi_out_owned_success(output)
extern C demo_prepare(database: *void, scenario: i32, output: **void) -> i32
@effects(filesystem)
@ffi_borrow(statement)
@ffi_borrow(output)
extern C demo_step(statement: *void, output: *i32) -> i32
@effects(filesystem)
@ffi_consume(statement)
extern C demo_finalize(statement: *void) -> i32

@effects(filesystem)
export resource Database {
    handle: *void

    drop {
        if (self.handle != null) {
            _: i32 = unsafe { demo_close(self.handle) }
        }
    }
}

@effects(filesystem)
export resource Statement {
    handle: *void

    drop {
        if (self.handle != null) {
            _: i32 = unsafe { demo_finalize(self.handle) }
        }
    }
}

@effects(filesystem)
export open(scenario: i32) -> result[Database, i32] {
    var raw: *void = null
    status: i32 = unsafe { demo_open(scenario, edit raw as **void) }
    // SQLite can return a valid handle even when opening fails.
    db: Database = Database { handle: raw }
    if (status != 0 || db.handle == null) { return .err(10) }
    return .ok(move db)
}

@depends_on(db)
@effects(filesystem)
export prepare(db: view Database, scenario: i32) -> result[Statement, i32] {
    var raw: *void = null
    status: i32 = unsafe { demo_prepare(db.handle, scenario, edit raw as **void) }
    statement: Statement = Statement { handle: raw }
    if (status != 0 || statement.handle == null) { return .err(20) }
    return .ok(move statement)
}

@effects(filesystem)
export query(db: view Database, scenario: i32) -> result[i32, i32] {
    statement: Statement = try prepare(db, scenario)
    if (scenario == 5) { return .err(40) }
    var value: i32 = 0
    step: i32 = unsafe { demo_step(statement.handle, edit value as *i32) }
    if (step != 0) { return .err(30) }
    return .ok(value)
}

// Consuming the owner ends its lifetime here. The same drop handles
// explicit close and automatic scope exit.
@effects(filesystem)
export close(db: Database) {}
