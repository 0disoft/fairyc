use std.num as num
use std.matcher as matcher
use sqlite as sqlite
use search as search
use std.bytes as bytes
use std.fs as fs
use std.memory as memory
use std.io as io
use std.process as process
use std.text as text

@effects(console)
report_failure(message: view str, code: i32) -> i32 {
    discard io.write_stderr(message)
    return code
}

@effects(console)
fail_input(message: view str, name: view []u8) -> i32 {
    if (name.len == 0) { return report_failure(message, 1) }
    discard io.write_stderr("sqlite-index: input \"")
    hex: view []u8 = b"0123456789abcdef"
    var start: usize = 0
    var c1: bool = false
    length: usize = name.len
    for i in 0..length {
        byte: u8 = name[i]
        lead: bool = byte == 194 && i + 1 < name.len && name[i + 1] >= 128 && name[i + 1] <= 159
        if (byte < 32 || byte == 127 || byte == 34 || byte == 92 || lead || c1) {
            if (start < i) { discard io.write_stderr_bytes(name[start..i]) }
            escape: [4]u8 = [92, 120, hex[(byte / 16) as usize], hex[(byte % 16) as usize]]
            discard io.write_stderr_bytes(view escape)
            start = i + 1
        }
        c1 = lead
    }
    if (start < name.len) { discard io.write_stderr_bytes(name[start..]) }
    discard io.write_stderr("\"\n")
    return report_failure(message, 1)
}

@effects(console)
report(lines: i64, matches: i64) -> i32 {
    if (!io.write("lines=").is_ok || !io.write_i64(lines).is_ok ||
        !io.write(" matches=").is_ok || !io.write_i64(matches).is_ok ||
        !io.write("\n").is_ok) {
        return report_failure("sqlite-index: cannot write result\n", 1)
    }
    return 0
}

@effects(filesystem, console)
scan_file(path: view str, name: view []u8, pattern: view []u8, fold: bool) -> result[search.Scan, i32] {
    input: fs.File = switch (fs.open_read_utf8(path)) {
        case .ok(file) : { move file }
        case .err(_) : { return .err(fail_input("sqlite-index: cannot open input\n", name)) }
    }
    var file: fs.File = move input
    var buffer: memory.Aligned = switch (memory.aligned(65536, 64)) {
        case .ok(value) : { move value }
        case .err(_) : { return .err(fail_input("sqlite-index: allocation failed\n", name)) }
    }
    var m: matcher.Matcher = switch (matcher.compile(pattern, fold)) {
        case .ok(value) : { move value }
        case .err(_) : { return .err(fail_input("sqlite-index: invalid pattern or allocation failure\n", name)) }
    }
    var state: search.Scan = search.start()
    for (true) {
        count: usize = switch (fs.read(edit file, memory.bytes_mut(edit buffer))) {
            case .ok(n) : { n }
            case .err(_) : { return .err(fail_input("sqlite-index: cannot read input\n", name)) }
        }
        if (count == 0) { break }
        bytes: view []u8 = memory.bytes(view buffer)
        state = search.feed(state, edit m, bytes[..count])
    }
    if (!fs.close(move file).is_ok) {
        return .err(fail_input("sqlite-index: cannot close input\n", name))
    }
    return .ok(search.finish(state))
}

@effects(filesystem, console)
scan_directory(path: view str, db: view sqlite.Database) -> result[i32, i32] {
    stmt: sqlite.Statement = try sqlite.prepare(db)
    code: i32 = scan_entries(path, view stmt, 0)
    if (code != 0) { return .ok(code) }
    lines: i64 = sqlite.total(db, 0)
    matches: i64 = sqlite.total(db, 1)
    if (lines < 0 || matches < 0) { return .ok(report_failure("sqlite-index: totals failed\n", 1)) }
    if (!sqlite.commit(db)) { return .ok(report_failure("sqlite-index: commit failed\n", 1)) }
    return .ok(report(lines, matches))
}

@effects(filesystem, console)
scan_entries(path: view str, stmt: view sqlite.Statement, depth: usize) -> i32 {
    if (depth > 64) { return report_failure("sqlite-index: directory nesting too deep\n", 1) }
    root: view []u8 = text.as_bytes(path)
    if (root.len == 0) { return report_failure("sqlite-index: cannot open directory\n", 1) }
    var directory: fs.ReadDir = switch (fs.read_dir_utf8(path)) {
        case .ok(opened) : { move opened }
        case .err(_) : { return report_failure("sqlite-index: cannot open directory\n", 1) }
    }
    var child: bytes.Buffer = bytes.empty()
    if (!bytes.append(edit child, root).is_ok ||
        (root[root.len - 1] != 47 && !bytes.append_byte(edit child, 47).is_ok)) {
        return report_failure("sqlite-index: cannot build child path\n", 1)
    }
    prefix: usize = bytes.len(view child)
    var name: [4096]u8 = [0 repeat 4096]
    for (true) {
        entry: fs.DirEntry = switch (fs.next_dir(edit directory, edit name)) {
            case .ok(value) : { value }
            case .err(_) : { return report_failure("sqlite-index: cannot read directory\n", 1) }
        }
        if (!entry.has_entry) { break }
        if (entry.is_reparse || (!fs.path_kind_is_file(entry.kind) && !fs.path_kind_is_directory(entry.kind))) { continue }
        name_bytes: view []u8 = view name
        leaf: view []u8 = name_bytes[..entry.name_length]
        if (bytes.equal(leaf, b"index.sqlite3") || bytes.equal(leaf, b"index.sqlite3-journal") ||
            bytes.equal(leaf, b"index.sqlite3-wal") || bytes.equal(leaf, b"index.sqlite3-shm")) {
            continue
        }
        if (!bytes.truncate(edit child, prefix).is_ok ||
            !bytes.append(edit child, name_bytes[..entry.name_length]).is_ok) {
            return report_failure("sqlite-index: cannot build child path\n", 1)
        }
        child_path: view str = switch (text.validate_utf8(bytes.view(view child))) {
            case .ok(value) : { value }
            case .err(_) : { return report_failure("sqlite-index: child path must be UTF-8\n", 1) }
        }
        if (fs.path_kind_is_directory(entry.kind)) {
            nested: i32 = scan_entries(child_path, stmt, depth + 1)
            if (nested != 0) { return nested }
            continue
        }
        cached: i32 = sqlite.visit(stmt, child_path)
        if (cached < 0) { return fail_input("sqlite-index: cannot inspect file\n", leaf) }
        if (cached == 1) { continue }
        file: search.Scan = switch (scan_file(child_path, name_bytes[..entry.name_length], b"error", false)) {
            case .ok(value) : { value }
            case .err(code) : { return code }
        }
        if (!sqlite.put(stmt, child_path, file.lines, file.matches)) {
            return report_failure("sqlite-index: insertion failed\n", 1)
        }
    }
    if (!fs.close_dir(move directory).is_ok) {
        return report_failure("sqlite-index: cannot close directory\n", 1)
    }
    return 0
}

@effects(filesystem, console)
main() -> i32 {
    if (process.arg_count() < 2 || process.arg_count() > 4) {
        return report_failure("usage: sqlite-index DIR | --count FILE PATTERN | --find TEXT | --export\n", 2)
    }
    var path: [4096]u8 = [0 repeat 4096]
    count: usize = switch (process.arg(1, edit path)) {
        case .ok(n) : { n }
        case .err(_) : { return report_failure("sqlite-index: invalid directory argument\n", 2) }
    }
    data: view []u8 = view path
    if (bytes.equal(data[..count], b"--count")) {
        if process.arg_count() != 4 { return 2 }
        var file_arg: [4096]u8 = [0 repeat 4096]
        var pattern: [4096]u8 = [0 repeat 4096]
        n := process.arg(2, edit file_arg) catch err { return 2 }
        k := process.arg(3, edit pattern) catch err { return 2 }
        filename: view []u8 = view file_arg
        needle: view []u8 = view pattern
        path_text := text.validate_utf8(filename[..n]) catch err { return 2 }
        stats := scan_file(path_text, filename[..n], needle[..k], true) catch err { return 1 }
        lines := num.i64_from_usize(stats.lines) catch err { return 1 }
        matches := num.i64_from_usize(stats.matches) catch err { return 1 }
        return report(lines, matches)
    }
    if (bytes.equal(data[..count], b"--find")) {
        if (process.arg_count() != 3) { return report_failure("sqlite-index: expected search text\n", 2) }
        var filter: [4096]u8 = [0 repeat 4096]
        size: usize = switch (process.arg(2, edit filter)) {
            case .ok(n) : { n }
            case .err(_) : { return report_failure("sqlite-index: invalid search text\n", 2) }
        }
        needle: view []u8 = view filter
        if (sqlite.query(needle[..size], 0) != 0) { return report_failure("sqlite-index: query failed\n", 1) }
        return 0
    }
    if (process.arg_count() != 2) { return report_failure("sqlite-index: extra argument\n", 2) }
    if (bytes.equal(data[..count], b"--export")) {
        if (sqlite.query(data[..0], 1) != 0) { return report_failure("sqlite-index: export failed\n", 1) }
        return 0
    }
    directory: view str = switch (text.validate_utf8(data[..count])) {
        case .ok(name) : { name }
        case .err(_) : { return report_failure("sqlite-index: path must be UTF-8\n", 2) }
    }
    db: sqlite.Database = switch (sqlite.open()) {
        case .ok(value) : { move value }
        case .err(_) : { return report_failure("sqlite-index: cannot open database\n", 1) }
    }
    return switch (scan_directory(directory, view db)) {
        case .ok(code) : { code }
        case .err(_) : { report_failure("sqlite-index: cannot prepare insertion\n", 1) }
    }
}
