use search as search
use std.bytes as bytes
use std.fs as fs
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
    discard io.write_stderr("file-search: input \"")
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
usage() -> i32 {
    return report_failure("usage: file-search FILE | file-search --dir DIR\n", 2)
}

@effects(console)
report(result: search.Scan) -> i32 {
    if (!io.write("lines=").is_ok || !io.write_usize(result.lines).is_ok ||
        !io.write(" matches=").is_ok || !io.write_usize(result.matches).is_ok ||
        !io.write("\n").is_ok) {
        return report_failure("file-search: cannot write result\n", 1)
    }
    return 0
}

@effects(filesystem, console)
scan_file(path: view str, name: view []u8) -> result[search.Scan, i32] {
    input: fs.File = switch (fs.open_read_utf8(path)) {
        case .ok(file) : { move file }
        case .err(_) : { return .err(fail_input("file-search: cannot open input\n", name)) }
    }
    var file: fs.File = move input
    var buffer: [4096]u8 = [0 repeat 4096]
    var state: search.Scan = search.start()
    for (true) {
        count: usize = switch (fs.read(edit file, edit buffer)) {
            case .ok(n) : { n }
            case .err(_) : { return .err(fail_input("file-search: cannot read input\n", name)) }
        }
        if (count == 0) { break }
        bytes: view []u8 = view buffer
        state = search.feed(state, bytes[..count])
    }
    if (!fs.close(move file).is_ok) {
        return .err(fail_input("file-search: cannot close input\n", name))
    }
    return .ok(search.finish(state))
}

@effects(filesystem, console)
scan_directory(path: view str) -> i32 {
    root: view []u8 = text.as_bytes(path)
    if (root.len == 0) { return report_failure("file-search: cannot open directory\n", 1) }
    var directory: fs.ReadDir = switch (fs.read_dir_utf8(path)) {
        case .ok(opened) : { move opened }
        case .err(_) : { return report_failure("file-search: cannot open directory\n", 1) }
    }
    var child: bytes.Buffer = bytes.empty()
    if (!bytes.append(edit child, root).is_ok ||
        (root[root.len - 1] != 47 && !bytes.append_byte(edit child, 47).is_ok)) {
        return report_failure("file-search: cannot build child path\n", 1)
    }
    prefix: usize = bytes.len(view child)
    var name: [4096]u8 = [0 repeat 4096]
    var total: search.Scan = search.start()
    for (true) {
        entry: fs.DirEntry = switch (fs.next_dir(edit directory, edit name)) {
            case .ok(value) : { value }
            case .err(_) : { return report_failure("file-search: cannot read directory\n", 1) }
        }
        if (!entry.has_entry) { break }
        if (!fs.path_kind_is_file(entry.kind) || entry.is_reparse) { continue }
        name_bytes: view []u8 = view name
        if (!bytes.truncate(edit child, prefix).is_ok ||
            !bytes.append(edit child, name_bytes[..entry.name_length]).is_ok) {
            return report_failure("file-search: cannot build child path\n", 1)
        }
        child_path: view str = switch (text.validate_utf8(bytes.view(view child))) {
            case .ok(value) : { value }
            case .err(_) : { return report_failure("file-search: child path must be UTF-8\n", 1) }
        }
        file: search.Scan = switch (scan_file(child_path, name_bytes[..entry.name_length])) {
            case .ok(value) : { value }
            case .err(code) : { return code }
        }
        total.lines += file.lines
        total.matches += file.matches
    }
    if (!fs.close_dir(move directory).is_ok) {
        return report_failure("file-search: cannot close directory\n", 1)
    }
    return report(total)
}

@effects(filesystem, console)
main() -> i32 {
    argc: usize = process.arg_count()
    if (argc != 2 && argc != 3) { return usage() }
    var path: [4096]u8 = [0 repeat 4096]
    var count: usize = switch (process.arg(1, edit path)) {
        case .ok(n) : { n }
        case .err(_) : { return report_failure("file-search: cannot read path argument\n", 2) }
    }
    first: view []u8 = view path
    directory_mode: bool = bytes.equal(first[..count], b"--dir")
    if (directory_mode != (argc == 3)) { return usage() }
    if (directory_mode) {
        count = switch (process.arg(2, edit path)) {
            case .ok(n) : { n }
            case .err(_) : { return report_failure("file-search: cannot read path argument\n", 2) }
        }
    }
    bytes: view []u8 = view path
    return switch (text.validate_utf8(bytes[..count])) {
        case .ok(name) : {
            if (directory_mode) { scan_directory(name) } else {
                switch (scan_file(name, b"")) {
                    case .ok(result) : { report(result) }
                    case .err(code) : { code }
                }
            }
        }
        case .err(_) : { report_failure("file-search: path must be UTF-8\n", 2) }
    }
}
