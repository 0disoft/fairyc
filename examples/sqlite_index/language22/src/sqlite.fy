use std.text as text

@effects(filesystem)
@ffi_out_owned(output)
extern C index_open(output: **void) -> i32
@effects(filesystem)
@ffi_consume_success(handle)
extern C index_close(handle: *void) -> i32
@effects(filesystem)
@ffi_borrow(database)
@ffi_out_owned_success(output)
extern C index_prepare(database: *void, output: **void) -> i32
@effects(filesystem)
@ffi_borrow(statement)
@ffi_borrow(path)
extern C index_put(statement: *void, path: *const u8, length: usize, lines: usize, matches: usize) -> i32
@effects(filesystem)
@ffi_consume(statement)
extern C index_finalize(statement: *void) -> i32

@effects(filesystem)
export resource Database {
    handle: *void

    drop {
        if (self.handle != null) {
            _: i32 = unsafe { index_close(self.handle) }
        }
    }
}

@effects(filesystem)
export resource Statement {
    handle: *void

    drop {
        if (self.handle != null) {
            _: i32 = unsafe { index_finalize(self.handle) }
        }
    }
}

@effects(filesystem)
export open() -> result[Database, i32] {
    var raw: *void = null
    status: i32 = unsafe { index_open(edit raw as **void) }
    // SQLite can return a valid handle even when opening fails.
    db: Database = Database { handle: raw }
    if (status != 0 || db.handle == null) { return .err(10) }
    return .ok(move db)
}

@depends_on(databaseRef)
@effects(filesystem)
export prepare(databaseRef: view Database) -> result[Statement, i32] {
    var raw: *void = null
    status: i32 = unsafe { index_prepare(databaseRef.handle, edit raw as **void) }
    statement: Statement = Statement { handle: raw }
    if (status != 0 || statement.handle == null) { return .err(20) }
    return .ok(move statement)
}

@effects(filesystem)
@ffi_borrow(database)
extern C index_commit(database: *void) -> i32

@effects(filesystem)
export put(stmt: view Statement, path: view str, lines: usize, matches: usize) -> bool {
    data: view []u8 = text.as_bytes(path)
    return unsafe { index_put(stmt.handle, data as *const u8, data.len, lines, matches) } == 0
}

@effects(filesystem)
export commit(db: view Database) -> bool {
    return unsafe { index_commit(db.handle) } == 0
}

@effects(filesystem)
@ffi_borrow(statement)
@ffi_borrow(path)
extern C index_visit(statement: *void, path: *const u8, length: usize) -> i32

@effects(filesystem)
@ffi_borrow(database)
extern C index_total(database: *void, matches: i32) -> i64

@effects(filesystem, console)
@ffi_borrow(query)
extern C index_query(query: *const u8, length: usize, compressed: i32) -> i32

@effects(filesystem)
export visit(stmt: view Statement, path: view str) -> i32 {
    data: view []u8 = text.as_bytes(path)
    return unsafe { index_visit(stmt.handle, data as *const u8, data.len) }
}

@effects(filesystem)
export total(db: view Database, matches: i32) -> i64 {
    return unsafe { index_total(db.handle, matches) }
}

@effects(filesystem, console)
export query(filter: view []u8, compressed: i32) -> i32 {
    return unsafe { index_query(filter as *const u8, filter.len, compressed) }
}
