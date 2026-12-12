module main;
import sqlite as sqlite;
import search as search;
import std::bytes as bytes;
import std::fs as fs;
import std::io as io;
import std::process as process;
import std::text as text;

@effects(console)
fn i32 fail(ref str message, i32 code) {
    discard io::write_stderr(message);
    return code;
}

@effects(console)
fn i32 fail_input(ref str message, ref u8[] name) {
    if (name.len == 0) { return fail(message, 1); }
    discard io::write_stderr("sqlite-index: input \"");
    let ref u8[] hex = b"0123456789abcdef";
    var usize start = 0;
    var bool c1 = false;
    let usize length = name.len;
    for (var usize i = 0; i < length; i += 1) {
        let u8 byte = name[i];
        let bool lead = byte == 194 && i + 1 < name.len && name[i + 1] >= 128 && name[i + 1] <= 159;
        if (byte < 32 || byte == 127 || byte == 34 || byte == 92 || lead || c1) {
            if (start < i) { discard io::write_stderr_bytes(name[start..i]); }
            let u8[4] escape = [92, 120, hex[(byte / 16) as usize], hex[(byte % 16) as usize]];
            discard io::write_stderr_bytes(ref escape);
            start = i + 1;
        }
        c1 = lead;
    }
    if (start < name.len) { discard io::write_stderr_bytes(name[start..]); }
    discard io::write_stderr("\"\n");
    return fail(message, 1);
}

@effects(console)
fn i32 report(i64 lines, i64 matches) {
    if (!io::write("lines=").is_ok || !io::write_i64(lines).is_ok ||
        !io::write(" matches=").is_ok || !io::write_i64(matches).is_ok ||
        !io::write("\n").is_ok) {
        return fail("sqlite-index: cannot write result\n", 1);
    }
    return 0;
}

@effects(filesystem, console)
fn Result<search::Scan, i32> scan_file(ref str path, ref u8[] name) {
    let fs::File input = switch (fs::open_read_utf8(path)) {
        case .ok(file) : { file }
        case .err(_) : { return .err(fail_input("sqlite-index: cannot open input\n", name)); }
    };
    var fs::File file = input;
    var u8[4096] buffer = [0; 4096];
    var search::Scan state = search::start();
    while (true) {
        let usize count = switch (fs::read(ref mut file, ref mut buffer)) {
            case .ok(n) : { n }
            case .err(_) : { return .err(fail_input("sqlite-index: cannot read input\n", name)); }
        };
        if (count == 0) { break; }
        let ref u8[] bytes = ref buffer;
        state = search::feed(state, bytes[..count]);
    }
    if (!fs::close(file).is_ok) {
        return .err(fail_input("sqlite-index: cannot close input\n", name));
    }
    return .ok(search::finish(state));
}

@effects(filesystem, console)
fn Result<i32, i32> scan_directory(ref str path, ref sqlite::Database db) {
    let sqlite::Statement stmt = db.prepare()?;
    let i32 code = scan_entries(path, ref stmt, 0);
    if (code != 0) { return .ok(code); }
    let i64 lines = sqlite::total(db, 0);
    let i64 matches = sqlite::total(db, 1);
    if (lines < 0 || matches < 0) { return .ok(fail("sqlite-index: totals failed\n", 1)); }
    if (!sqlite::commit(db)) { return .ok(fail("sqlite-index: commit failed\n", 1)); }
    return .ok(report(lines, matches));
}

@effects(filesystem, console)
fn i32 scan_entries(ref str path, ref sqlite::Statement stmt, usize depth) {
    if (depth > 64) { return fail("sqlite-index: directory nesting too deep\n", 1); }
    let ref u8[] root = text::as_bytes(path);
    if (root.len == 0) { return fail("sqlite-index: cannot open directory\n", 1); }
    var fs::ReadDir directory = switch (fs::read_dir_utf8(path)) {
        case .ok(opened) : { opened }
        case .err(_) : { return fail("sqlite-index: cannot open directory\n", 1); }
    };
    var bytes::Buffer child = bytes::empty();
    if (!bytes::append(ref mut child, root).is_ok ||
        (root[root.len - 1] != 47 && !bytes::append_byte(ref mut child, 47).is_ok)) {
        return fail("sqlite-index: cannot build child path\n", 1);
    }
    let usize prefix = bytes::len(ref child);
    var u8[4096] name = [0; 4096];
    while (true) {
        let fs::DirEntry entry = switch (fs::next_dir(ref mut directory, ref mut name)) {
            case .ok(value) : { value }
            case .err(_) : { return fail("sqlite-index: cannot read directory\n", 1); }
        };
        if (!entry.has_entry) { break; }
        if (entry.is_reparse || (!fs::path_kind_is_file(entry.kind) && !fs::path_kind_is_directory(entry.kind))) { continue; }
        let ref u8[] name_bytes = ref name;
        let ref u8[] leaf = name_bytes[..entry.name_length];
        if (bytes::equal(leaf, b"index.sqlite3") || bytes::equal(leaf, b"index.sqlite3-journal") ||
            bytes::equal(leaf, b"index.sqlite3-wal") || bytes::equal(leaf, b"index.sqlite3-shm")) {
            continue;
        }
        if (!bytes::truncate(ref mut child, prefix).is_ok ||
            !bytes::append(ref mut child, name_bytes[..entry.name_length]).is_ok) {
            return fail("sqlite-index: cannot build child path\n", 1);
        }
        let ref str child_path = switch (text::validate_utf8(bytes::view(ref child))) {
            case .ok(value) : { value }
            case .err(_) : { return fail("sqlite-index: child path must be UTF-8\n", 1); }
        };
        if (fs::path_kind_is_directory(entry.kind)) {
            let i32 nested = scan_entries(child_path, stmt, depth + 1);
            if (nested != 0) { return nested; }
            continue;
        }
        let i32 cached = sqlite::visit(stmt, child_path);
        if (cached < 0) { return fail_input("sqlite-index: cannot inspect file\n", leaf); }
        if (cached == 1) { continue; }
        let search::Scan file = switch (scan_file(child_path, name_bytes[..entry.name_length])) {
            case .ok(value) : { value }
            case .err(code) : { return code; }
        };
        if (!sqlite::put(stmt, child_path, file.lines, file.matches)) {
            return fail("sqlite-index: insertion failed\n", 1);
        }
    }
    if (!fs::close_dir(directory).is_ok) {
        return fail("sqlite-index: cannot close directory\n", 1);
    }
    return 0;
}

@effects(filesystem, console)
fn i32 main() {
    if (process::arg_count() < 2 || process::arg_count() > 3) {
        return fail("usage: sqlite-index DIR | --find TEXT | --export\n", 2);
    }
    var u8[4096] path = [0; 4096];
    let usize count = switch (process::arg(1, ref mut path)) {
        case .ok(n) : { n }
        case .err(_) : { return fail("sqlite-index: invalid directory argument\n", 2); }
    };
    let ref u8[] data = ref path;
    if (bytes::equal(data[..count], b"--find")) {
        if (process::arg_count() != 3) { return fail("sqlite-index: expected search text\n", 2); }
        var u8[4096] filter = [0; 4096];
        let usize size = switch (process::arg(2, ref mut filter)) {
            case .ok(n) : { n }
            case .err(_) : { return fail("sqlite-index: invalid search text\n", 2); }
        };
        let ref u8[] needle = ref filter;
        if (sqlite::query(needle[..size], 0) != 0) { return fail("sqlite-index: query failed\n", 1); }
        return 0;
    }
    if (process::arg_count() != 2) { return fail("sqlite-index: extra argument\n", 2); }
    if (bytes::equal(data[..count], b"--export")) {
        if (sqlite::query(data[..0], 1) != 0) { return fail("sqlite-index: export failed\n", 1); }
        return 0;
    }
    let ref str directory = switch (text::validate_utf8(data[..count])) {
        case .ok(name) : { name }
        case .err(_) : { return fail("sqlite-index: path must be UTF-8\n", 2); }
    };
    let sqlite::Database db = switch (sqlite::open()) {
        case .ok(value) : { value }
        case .err(_) : { return fail("sqlite-index: cannot open database\n", 1); }
    };
    return switch (scan_directory(directory, ref db)) {
        case .ok(code) : { code }
        case .err(_) : { fail("sqlite-index: cannot prepare insertion\n", 1) }
    };
}
