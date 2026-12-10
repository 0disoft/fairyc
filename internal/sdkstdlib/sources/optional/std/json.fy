module std::json;

import std::num as num;
import std::text as text;

pub struct Limits {
    usize max_bytes;
    usize max_tokens;
    usize max_depth;
}

pub enum TokenKind {
    ObjectStart;
    ObjectEnd;
    ArrayStart;
    ArrayEnd;
    String;
    Number;
    True;
    False;
    Null;
}

pub struct Token {
    TokenKind kind;
    usize start;
    usize end;
}

pub enum ErrorKind {
    Syntax;
    UnexpectedEnd;
    InvalidEscape;
    InvalidUTF8;
    ByteLimit;
    TokenLimit;
    DepthLimit;
    SourceLength;
    OutputTooSmall;
}

pub struct Error {
    ErrorKind kind;
    usize offset;
}

/// Each bit position records the state of one open container.
pub resource Cursor {
    usize objects;
    usize pending_keys;
    usize has_values;
    usize depth;
    usize offset;
    usize tokens;
    usize source_len;
    Limits limits;

    cleanup {}
}

pub fn usize depth_capacity() {
    return 64;
}

/// Validate the byte budget and UTF-8 before returning a cursor for this unchanged input.
pub fn Result<Cursor, Error> start(ref u8[] source, Limits limits) {
    if (source.len > limits.max_bytes) {
        return .err(Error{.kind = .ByteLimit, .offset = limits.max_bytes});
    }
    if (limits.max_depth > depth_capacity()) {
        return .err(Error{.kind = .DepthLimit, .offset = 0});
    }
    check_utf8(source)?;
    return .ok(Cursor{
        .objects = 0, .pending_keys = 0, .has_values = 0,
        .depth = 0, .offset = 0, .tokens = 0, .source_len = source.len, .limits = limits,
    });
}

/// Return the next token, or .none after validating the end of the single JSON value.
/// On failure the cursor stays at the previous token. The caller must supply the same bytes.
pub fn Result<Option<Token>, Error> next(ref mut Cursor cursor, ref u8[] source) {
    if (source.len != cursor.source_len) {
        return .err(Error{.kind = .SourceLength, .offset = cursor.offset});
    }
    var usize at = skip_space(source, cursor.offset);
    if (cursor.depth == 0 && cursor.tokens != 0) {
        if (at == source.len) {
            cursor.offset = at;
            return .ok(.none);
        }
        return .err(Error{.kind = .Syntax, .offset = at});
    }
    if (at == source.len) {
        return .err(Error{.kind = .UnexpectedEnd, .offset = at});
    }

    let usize one = 1;
    var usize frame = 0;
    if (cursor.depth != 0) {
        frame = one << (cursor.depth - 1);
        let bool object = (cursor.objects & frame) != 0;
        let bool needs_value = (cursor.pending_keys & frame) != 0;
        let bool has_value = (cursor.has_values & frame) != 0;
        let u8 close = if (object) {125} else {93};
        if (!needs_value && source[at] == close) {
            ensure_token_budget(cursor.tokens, cursor.limits.max_tokens, at)?;
            let TokenKind kind = if (object) {.ObjectEnd} else {.ArrayEnd};
            cursor.depth -= 1;
            cursor.offset = at + 1;
            cursor.tokens += 1;
            return .ok(.some(Token{.kind = kind, .start = at, .end = at + 1}));
        }
        if (needs_value || has_value) {
            let u8 separator = if (needs_value) {58} else {44};
            if (source[at] != separator) {
                return .err(Error{.kind = .Syntax, .offset = at});
            }
            at = skip_space(source, at + 1);
            if (at == source.len) {
                return .err(Error{.kind = .UnexpectedEnd, .offset = at});
            }
        }
        if (object && !needs_value) {
            if (source[at] != 34) {
                return .err(Error{.kind = .Syntax, .offset = at});
            }
            ensure_token_budget(cursor.tokens, cursor.limits.max_tokens, at)?;
            let usize end = string_end(source, at)?;
            cursor.pending_keys |= frame;
            cursor.offset = end;
            cursor.tokens += 1;
            return .ok(.some(Token{.kind = .String, .start = at, .end = end}));
        }
    }

    ensure_token_budget(cursor.tokens, cursor.limits.max_tokens, at)?;
    let u8 first = source[at];
    let bool opens = first == 123 || first == 91;
    if (opens && cursor.depth == cursor.limits.max_depth) {
        return .err(Error{.kind = .DepthLimit, .offset = at});
    }
    let Token token = value(source, at)?;
    cursor.pending_keys = clear_bit(cursor.pending_keys, frame);
    cursor.has_values |= frame;
    if (opens) {
        let usize child = one << cursor.depth;
        cursor.objects = if (first == 123) {cursor.objects | child} else {clear_bit(cursor.objects, child)};
        cursor.pending_keys = clear_bit(cursor.pending_keys, child);
        cursor.has_values = clear_bit(cursor.has_values, child);
        cursor.depth += 1;
    }
    cursor.offset = token.end;
    cursor.tokens += 1;
    return .ok(.some(token));
}

fn usize clear_bit(usize bits, usize bit) {
    return bits ^ (bits & bit);
}

/// Decode one exact quoted token into caller-owned UTF-8 bytes. Failed writes preserve output.
pub fn Result<usize, Error> decode_string(ref u8[] quoted, ref mut u8[] output) {
    check_utf8(quoted)?;
    if (quoted.len == 0 || quoted[0] != 34) {
        return .err(Error{.kind = .Syntax, .offset = 0});
    }
    let StringSpan checked = scan_string(quoted, 0, output, false)?;
    if (checked.end != quoted.len) {
        return .err(Error{.kind = .Syntax, .offset = checked.end});
    }
    if (checked.length > output.len) {
        return .err(Error{.kind = .OutputTooSmall, .offset = quoted.len - 1});
    }
    let StringSpan decoded = scan_string(quoted, 0, output, true)?;
    return .ok(decoded.length);
}

fn Result<bool, Error> check_utf8(ref u8[] source) {
    return switch (text::validate_utf8_detailed(source)) {
        case .ok(_): { .ok(true) }
        case .err(failure): { .err(Error{.kind = .InvalidUTF8, .offset = failure.valid_prefix_len}) }
    };
}

fn Result<bool, Error> ensure_token_budget(usize used, usize limit, usize at) {
    if (used == limit) {
        return .err(Error{.kind = .TokenLimit, .offset = at});
    }
    return .ok(true);
}

fn usize skip_space(ref u8[] source, usize at) {
    var usize pos = at;
    while (pos < source.len) {
        let u8 byte = source[pos];
        if (byte != 32 && byte != 9 && byte != 10 && byte != 13) {
            break;
        }
        pos += 1;
    }
    return pos;
}

fn Result<Token, Error> value(ref u8[] source, usize at) {
    let u8 first = source[at];
    if (first == 123) { return .ok(Token{.kind = .ObjectStart, .start = at, .end = at + 1}); }
    if (first == 91) { return .ok(Token{.kind = .ArrayStart, .start = at, .end = at + 1}); }
    if (first == 34) { return .ok(Token{.kind = .String, .start = at, .end = string_end(source, at)?}); }
    if (first == 45 || digit(first)) {
        return .ok(Token{.kind = .Number, .start = at, .end = number_end(source, at)?});
    }
    if (first == 116) { return literal(source, at, b"true", .True); }
    if (first == 102) { return literal(source, at, b"false", .False); }
    if (first == 110) { return literal(source, at, b"null", .Null); }
    return .err(Error{.kind = .Syntax, .offset = at});
}

fn Error expected_byte(ref u8[] source, usize at) {
    let ErrorKind kind = if (at == source.len) {.UnexpectedEnd} else {.Syntax};
    return Error{.kind = kind, .offset = at};
}

fn Result<Token, Error> literal(ref u8[] source, usize at, ref u8[] spelling, TokenKind kind) {
    var usize index = 0;
    while (index < spelling.len) {
        if (index == source.len - at || source[at + index] != spelling[index]) {
            return .err(expected_byte(source, at + index));
        }
        index += 1;
    }
    return .ok(Token{.kind = kind, .start = at, .end = at + index});
}

fn bool digit(u8 byte) {
    return byte >= 48 && byte <= 57;
}

fn usize skip_digits(ref u8[] source, usize at) {
    var usize pos = at;
    while (pos < source.len && digit(source[pos])) {
        pos += 1;
    }
    return pos;
}

fn Result<usize, Error> number_end(ref u8[] source, usize at) {
    var usize pos = at;
    if (source[pos] == 45) {
        pos += 1;
    }
    if (pos == source.len || !digit(source[pos])) {
        return .err(expected_byte(source, pos));
    }
    if (source[pos] == 48) {
        pos += 1;
        if (pos < source.len && digit(source[pos])) {
            return .err(Error{.kind = .Syntax, .offset = pos});
        }
    } else {
        pos = skip_digits(source, pos);
    }
    if (pos < source.len && source[pos] == 46) {
        let usize first = pos + 1;
        pos = skip_digits(source, first);
        if (pos == first) {
            return .err(expected_byte(source, first));
        }
    }
    if (pos < source.len && (source[pos] == 69 || source[pos] == 101)) {
        pos += 1;
        if (pos < source.len && (source[pos] == 43 || source[pos] == 45)) {
            pos += 1;
        }
        let usize first = pos;
        pos = skip_digits(source, first);
        if (pos == first) {
            return .err(expected_byte(source, first));
        }
    }
    return .ok(pos);
}

struct StringSpan {
    usize end;
    usize length;
}

struct Escape {
    usize end;
    usize point;
}

fn Result<usize, Error> string_end(ref u8[] source, usize begin) {
    var u8[1] unused = [0];
    let StringSpan span = scan_string(source, begin, ref mut unused, false)?;
    return .ok(span.end);
}

fn Result<StringSpan, Error> scan_string(ref u8[] source, usize begin, ref mut u8[] output, bool write) {
    var usize at = begin + 1;
    var usize length = 0;
    while (at < source.len) {
        let u8 byte = source[at];
        if (byte == 34) {
            return .ok(StringSpan{.end = at + 1, .length = length});
        }
        if (byte < 32) {
            return .err(Error{.kind = .Syntax, .offset = at});
        }
        if (byte == 92) {
            let Escape decoded = escape(source, at)?;
            let usize width = scalar_width(decoded.point);
            if (write) {
                write_scalar(output, length, decoded.point, width);
            }
            length += width;
            at = decoded.end;
        } else {
            if (write) {
                output[length] = byte;
            }
            length += 1;
            at += 1;
        }
    }
    return .err(Error{.kind = .UnexpectedEnd, .offset = at});
}

fn Result<Escape, Error> escape(ref u8[] source, usize slash) {
    let usize at = slash + 1;
    if (at == source.len) {
        return .err(Error{.kind = .UnexpectedEnd, .offset = at});
    }
    let u8 code = source[at];
    if (code == 117) {
        let usize high = hex_unit(source, at + 1)?;
        let usize end = at + 5;
        if (high < 55296 || high > 57343) {
            return .ok(Escape{.end = end, .point = high});
        }
        if (high >= 56320) {
            return .err(Error{.kind = .InvalidEscape, .offset = slash});
        }
        if (end == source.len) {
            return .err(Error{.kind = .UnexpectedEnd, .offset = end});
        }
        if (source[end] != 92) {
            return .err(Error{.kind = .InvalidEscape, .offset = end});
        }
        if (end + 1 == source.len) {
            return .err(Error{.kind = .UnexpectedEnd, .offset = end + 1});
        }
        if (source[end + 1] != 117) {
            return .err(Error{.kind = .InvalidEscape, .offset = end + 1});
        }
        let usize low = hex_unit(source, end + 2)?;
        if (low < 56320 || low > 57343) {
            return .err(Error{.kind = .InvalidEscape, .offset = end});
        }
        return .ok(Escape{.end = end + 6, .point = 65536 + (high - 55296) * 1024 + low - 56320});
    }
    var u8 byte = code;
    if (code == 98) {
        byte = 8;
    } else if (code == 102) {
        byte = 12;
    } else if (code == 110) {
        byte = 10;
    } else if (code == 114) {
        byte = 13;
    } else if (code == 116) {
        byte = 9;
    } else if (code != 34 && code != 47 && code != 92) {
        return .err(Error{.kind = .InvalidEscape, .offset = at});
    }
    return .ok(Escape{.end = at + 1, .point = byte as usize});
}

fn Result<usize, Error> hex_unit(ref u8[] source, usize at) {
    var usize point = 0;
    var usize index = 0;
    while (index < 4) {
        let usize pos = at + index;
        if (pos == source.len) {
            return .err(Error{.kind = .UnexpectedEnd, .offset = pos});
        }
        let u8 byte = source[pos];
        var usize nibble = 0;
        if (digit(byte)) {
            nibble = (byte - 48) as usize;
        } else if (byte >= 65 && byte <= 70) {
            nibble = (byte - 65) as usize + 10;
        } else if (byte >= 97 && byte <= 102) {
            nibble = (byte - 97) as usize + 10;
        } else {
            return .err(Error{.kind = .InvalidEscape, .offset = pos});
        }
        point = point * 16 + nibble;
        index += 1;
    }
    return .ok(point);
}

fn usize scalar_width(usize point) {
    if (point < 128) { return 1; }
    if (point < 2048) { return 2; }
    if (point < 65536) { return 3; }
    return 4;
}

fn void write_scalar(ref mut u8[] output, usize start, usize point, usize width) {
    var usize remaining = point;
    var usize index = width - 1;
    while (index != 0) {
        output[start + index] = octet(128 + remaining % 64);
        remaining /= 64;
        index -= 1;
    }
    let usize lead = if (width == 4) {240} else if (width == 3) {224} else if (width == 2) {192} else {0};
    output[start] = octet(lead + remaining);
}

fn u8 octet(usize byte) {
    // write_scalar derives a single octet from a validated Unicode scalar.
    let i64 value = switch (num::i64_from_usize(byte)) {
        case .ok(value): { value }
        case .err(_): { assert(false); 0 }
    };
    return switch (num::u8_from_i64(value)) {
        case .ok(value): { value }
        case .err(_): { assert(false); 0 }
    };
}
