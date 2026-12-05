module main;

import ledger as ledger;
import std::io as io;

@effects(console)
fn i32 main() {
    var u8[262] buffer = [0; 262];
    var usize length = 0;
    while (length < 262) {
        let usize count = switch (io::read_stdin(ref mut buffer[length..])) {
            case .ok(n) : { n }
            case .err(_) : { return 1; }
        };
        if (count == 0) { break; }
        length += count;
    }
    let ref u8[] data = ref buffer;
    let i32 result = ledger::parse(data[..length]);
    if (!io::write_i32(result).is_ok || !io::write("\n").is_ok) { return 1; }
    return 0;
}
