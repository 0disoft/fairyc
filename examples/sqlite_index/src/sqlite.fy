module sqlite;
import std::text as text;

@effects(filesystem)
@ffi_out_owned(output)
unsafe extern C fn i32 index_open(ptr mut ptr mut void output);
@effects(filesystem)
@ffi_consume_success(handle)
unsafe extern C fn i32 index_close(ptr mut void handle);
@effects(filesystem)
@ffi_borrow(database)
@ffi_out_owned_success(output)
unsafe extern C fn i32 index_prepare(ptr mut void database, ptr mut ptr mut void output);
@effects(filesystem)
@ffi_borrow(statement)
@ffi_borrow(path)
unsafe extern C fn i32 index_put(ptr mut void statement, ptr u8 path, usize length, usize lines, usize matches);
@effects(filesystem)
@ffi_consume(statement)
unsafe extern C fn i32 index_finalize(ptr mut void statement);

@effects(filesystem)
pub resource Database {
    ptr mut void handle;

    cleanup {
        if (this.handle != null) {
            let i32 _ = unsafe { index_close(this.handle) };
        }
    }
}

@effects(filesystem)
pub resource Statement {
    ptr mut void handle;

    cleanup {
        if (this.handle != null) {
            let i32 _ = unsafe { index_finalize(this.handle) };
        }
    }
}

@effects(filesystem)
pub fn Result<Database, i32> open() {
    var ptr mut void raw = null;
    let i32 status = unsafe { index_open(ref mut raw as ptr mut ptr mut void) };
    // SQLite can return a valid handle even when opening fails.
    let Database db = Database { .handle = raw };
    if (status != 0 || db.handle == null) { return .err(10); }
    return .ok(db);
}

@depends_on(this)
@effects(filesystem)
pub fn Result<Statement, i32> Database::prepare(ref Database this) {
    var ptr mut void raw = null;
    let i32 status = unsafe { index_prepare(this.handle, ref mut raw as ptr mut ptr mut void) };
    let Statement statement = Statement { .handle = raw };
    if (status != 0 || statement.handle == null) { return .err(20); }
    return .ok(statement);
}

@effects(filesystem)
@ffi_borrow(database)
unsafe extern C fn i32 index_commit(ptr mut void database);

@effects(filesystem)
pub fn bool put(ref Statement stmt, ref str path, usize lines, usize matches) {
    let ref u8[] data = text::as_bytes(path);
    return unsafe { index_put(stmt.handle, data as ptr u8, data.len, lines, matches) } == 0;
}

@effects(filesystem)
pub fn bool commit(ref Database db) {
    return unsafe { index_commit(db.handle) } == 0;
}

@effects(filesystem)
@ffi_borrow(statement)
@ffi_borrow(path)
unsafe extern C fn i32 index_visit(ptr mut void statement, ptr u8 path, usize length);

@effects(filesystem)
@ffi_borrow(database)
unsafe extern C fn i64 index_total(ptr mut void database, i32 matches);

@effects(filesystem, console)
@ffi_borrow(query)
unsafe extern C fn i32 index_query(ptr u8 query, usize length, i32 compressed);

@effects(filesystem)
pub fn i32 visit(ref Statement stmt, ref str path) {
    let ref u8[] data = text::as_bytes(path);
    return unsafe { index_visit(stmt.handle, data as ptr u8, data.len) };
}

@effects(filesystem)
pub fn i64 total(ref Database db, i32 matches) {
    return unsafe { index_total(db.handle, matches) };
}

@effects(filesystem, console)
pub fn i32 query(ref u8[] filter, i32 compressed) {
    return unsafe { index_query(filter as ptr u8, filter.len, compressed) };
}
