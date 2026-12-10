module main;

import std::json as json;

fn Result<bool, json::Error> valid() {
    let ref u8[] input = b"null";
    var json::Cursor cursor = json::start(input, json::Limits { .max_bytes = 4, .max_tokens = 1, .max_depth = 0 })?;
    let Option<json::Token> first = json::next(ref mut cursor, input)?;
    let Option<json::Token> end = json::next(ref mut cursor, input)?;
    return switch (first) {
        case .none: { .ok(false) }
        case .some(token): {
            switch (end) {
                case .none: { .ok(token.start == 0 && token.end == 4) }
                case .some(_): { .ok(false) }
            }
        }
    };
}

fn i32 main() {
    let bool passed = switch (valid()) {
        case .ok(value): { value }
        case .err(_): { false }
    };
    return if (passed) { 0 } else { 1 };
}
