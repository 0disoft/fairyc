use std.num as num
use std.text as text

export struct Limits {
    max_bytes: usize
    max_tokens: usize
    max_depth: usize
}

export enum TokenKind {
    ObjectStart
    ObjectEnd
    ArrayStart
    ArrayEnd
    String
    Number
    True
    False
    Null
}

export struct Token {
    kind: TokenKind
    start: usize
    end: usize
}

export enum ErrorKind {
    Syntax
    UnexpectedEnd
    InvalidEscape
    InvalidUTF8
    ByteLimit
    TokenLimit
    DepthLimit
    SourceLength
    OutputTooSmall
}

export struct Error {
    kind: ErrorKind
    offset: usize
}

/// Each bit position records the state of one open container.
export resource Cursor {
    objects: usize
    pending_keys: usize
    has_values: usize
    depth: usize
    offset: usize
    tokens: usize
    source_len: usize
    limits: Limits

    drop {}
}

export depth_capacity() -> usize {
    return 64
}

/// Validate the byte budget and UTF-8 before returning a cursor for this unchanged input.
export start(source: view []u8, limits: Limits) -> result[Cursor, Error] {
    if (source.len > limits.max_bytes) {
        return .err(Error{kind: .ByteLimit, offset: limits.max_bytes})
    }
    if (limits.max_depth > depth_capacity()) {
        return .err(Error{kind: .DepthLimit, offset: 0})
    }
    try check_utf8(source)
    return .ok(Cursor{
        objects: 0, pending_keys: 0, has_values: 0,
        depth: 0, offset: 0, tokens: 0, source_len: source.len, limits: limits,
    })
}

/// Return the next token, or .none after validating the end of the single JSON value.
/// On failure the cursor stays at the previous token. The caller must supply the same bytes.
export next(cursor: edit Cursor, source: view []u8) -> result[option[Token], Error] {
    if (source.len != cursor.source_len) {
        return .err(Error{kind: .SourceLength, offset: cursor.offset})
    }
    var at: usize = skip_space(source, cursor.offset)
    if (cursor.depth == 0 && cursor.tokens != 0) {
        if (at == source.len) {
            cursor.offset = at
            return .ok(.none)
        }
        return .err(Error{kind: .Syntax, offset: at})
    }
    if (at == source.len) {
        return .err(Error{kind: .UnexpectedEnd, offset: at})
    }

    one: usize = 1
    var frame: usize = 0
    if (cursor.depth != 0) {
        frame = one << (cursor.depth - 1)
        object: bool = (cursor.objects & frame) != 0
        needs_value: bool = (cursor.pending_keys & frame) != 0
        has_value: bool = (cursor.has_values & frame) != 0
        close: u8 = if (object) {125} else {93}
        if (!needs_value && source[at] == close) {
            try ensure_token_budget(cursor.tokens, cursor.limits.max_tokens, at)
            kind: TokenKind = if (object) {.ObjectEnd} else {.ArrayEnd}
            cursor.depth -= 1
            cursor.offset = at + 1
            cursor.tokens += 1
            return .ok(.some(Token{kind: kind, start: at, end: at + 1}))
        }
        if (needs_value || has_value) {
            separator: u8 = if (needs_value) {58} else {44}
            if (source[at] != separator) {
                return .err(Error{kind: .Syntax, offset: at})
            }
            at = skip_space(source, at + 1)
            if (at == source.len) {
                return .err(Error{kind: .UnexpectedEnd, offset: at})
            }
        }
        if (object && !needs_value) {
            if (source[at] != 34) {
                return .err(Error{kind: .Syntax, offset: at})
            }
            try ensure_token_budget(cursor.tokens, cursor.limits.max_tokens, at)
            end: usize = try string_end(source, at)
            cursor.pending_keys |= frame
            cursor.offset = end
            cursor.tokens += 1
            return .ok(.some(Token{kind: .String, start: at, end: end}))
        }
    }

    try ensure_token_budget(cursor.tokens, cursor.limits.max_tokens, at)
    first: u8 = source[at]
    opens: bool = first == 123 || first == 91
    if (opens && cursor.depth == cursor.limits.max_depth) {
        return .err(Error{kind: .DepthLimit, offset: at})
    }
    token: Token = try value(source, at)
    cursor.pending_keys = clear_bit(cursor.pending_keys, frame)
    cursor.has_values |= frame
    if (opens) {
        child: usize = one << cursor.depth
        cursor.objects = if (first == 123) {cursor.objects | child} else {clear_bit(cursor.objects, child)}
        cursor.pending_keys = clear_bit(cursor.pending_keys, child)
        cursor.has_values = clear_bit(cursor.has_values, child)
        cursor.depth += 1
    }
    cursor.offset = token.end
    cursor.tokens += 1
    return .ok(.some(token))
}

clear_bit(bits: usize, bit: usize) -> usize {
    return bits ^ (bits & bit)
}

/// Decode one exact quoted token into caller-owned UTF-8 bytes. Failed writes preserve output.
export decode_string(quoted: view []u8, output: edit []u8) -> result[usize, Error] {
    try check_utf8(quoted)
    if (quoted.len == 0 || quoted[0] != 34) {
        return .err(Error{kind: .Syntax, offset: 0})
    }
    checked: StringSpan = try scan_string(quoted, 0, output, false)
    if (checked.end != quoted.len) {
        return .err(Error{kind: .Syntax, offset: checked.end})
    }
    if (checked.length > output.len) {
        return .err(Error{kind: .OutputTooSmall, offset: quoted.len - 1})
    }
    decoded: StringSpan = try scan_string(quoted, 0, output, true)
    return .ok(decoded.length)
}

check_utf8(source: view []u8) -> result[bool, Error] {
    return switch (text.validate_utf8_detailed(source)) {
        case .ok(_): { .ok(true) }
        case .err(failure): { .err(Error{kind: .InvalidUTF8, offset: failure.valid_prefix_len}) }
    }
}

ensure_token_budget(used: usize, limit: usize, at: usize) -> result[bool, Error] {
    if (used == limit) {
        return .err(Error{kind: .TokenLimit, offset: at})
    }
    return .ok(true)
}

skip_space(source: view []u8, at: usize) -> usize {
    var pos: usize = at
    for (pos < source.len) {
        byte: u8 = source[pos]
        if (byte != 32 && byte != 9 && byte != 10 && byte != 13) {
            break
        }
        pos += 1
    }
    return pos
}

value(source: view []u8, at: usize) -> result[Token, Error] {
    first: u8 = source[at]
    if (first == 123) { return .ok(Token{kind: .ObjectStart, start: at, end: at + 1}) }
    if (first == 91) { return .ok(Token{kind: .ArrayStart, start: at, end: at + 1}) }
    if (first == 34) { return .ok(Token{kind: .String, start: at, end: try string_end(source, at)}) }
    if (first == 45 || digit(first)) {
        return .ok(Token{kind: .Number, start: at, end: try number_end(source, at)})
    }
    if (first == 116) { return literal(source, at, b"true", .True) }
    if (first == 102) { return literal(source, at, b"false", .False) }
    if (first == 110) { return literal(source, at, b"null", .Null) }
    return .err(Error{kind: .Syntax, offset: at})
}

expected_byte(source: view []u8, at: usize) -> Error {
    kind: ErrorKind = if (at == source.len) {.UnexpectedEnd} else {.Syntax}
    return Error{kind: kind, offset: at}
}

literal(source: view []u8, at: usize, spelling: view []u8, kind: TokenKind) -> result[Token, Error] {
    var index: usize = 0
    for (index < spelling.len) {
        if (index == source.len - at || source[at + index] != spelling[index]) {
            return .err(expected_byte(source, at + index))
        }
        index += 1
    }
    return .ok(Token{kind: kind, start: at, end: at + index})
}

digit(byte: u8) -> bool {
    return byte >= 48 && byte <= 57
}

skip_digits(source: view []u8, at: usize) -> usize {
    var pos: usize = at
    for (pos < source.len && digit(source[pos])) {
        pos += 1
    }
    return pos
}

number_end(source: view []u8, at: usize) -> result[usize, Error] {
    var pos: usize = at
    if (source[pos] == 45) {
        pos += 1
    }
    if (pos == source.len || !digit(source[pos])) {
        return .err(expected_byte(source, pos))
    }
    if (source[pos] == 48) {
        pos += 1
        if (pos < source.len && digit(source[pos])) {
            return .err(Error{kind: .Syntax, offset: pos})
        }
    } else {
        pos = skip_digits(source, pos)
    }
    if (pos < source.len && source[pos] == 46) {
        first: usize = pos + 1
        pos = skip_digits(source, first)
        if (pos == first) {
            return .err(expected_byte(source, first))
        }
    }
    if (pos < source.len && (source[pos] == 69 || source[pos] == 101)) {
        pos += 1
        if (pos < source.len && (source[pos] == 43 || source[pos] == 45)) {
            pos += 1
        }
        first: usize = pos
        pos = skip_digits(source, first)
        if (pos == first) {
            return .err(expected_byte(source, first))
        }
    }
    return .ok(pos)
}

struct StringSpan {
    end: usize
    length: usize
}

struct Escape {
    end: usize
    point: usize
}

string_end(source: view []u8, begin: usize) -> result[usize, Error] {
    var unused: [1]u8 = [0]
    span: StringSpan = try scan_string(source, begin, edit unused, false)
    return .ok(span.end)
}

scan_string(source: view []u8, begin: usize, output: edit []u8, write: bool) -> result[StringSpan, Error] {
    var at: usize = begin + 1
    var length: usize = 0
    for (at < source.len) {
        byte: u8 = source[at]
        if (byte == 34) {
            return .ok(StringSpan{end: at + 1, length: length})
        }
        if (byte < 32) {
            return .err(Error{kind: .Syntax, offset: at})
        }
        if (byte == 92) {
            decoded: Escape = try escape(source, at)
            width: usize = scalar_width(decoded.point)
            if (write) {
                write_scalar(output, length, decoded.point, width)
            }
            length += width
            at = decoded.end
        } else {
            if (write) {
                output[length] = byte
            }
            length += 1
            at += 1
        }
    }
    return .err(Error{kind: .UnexpectedEnd, offset: at})
}

escape(source: view []u8, slash: usize) -> result[Escape, Error] {
    at: usize = slash + 1
    if (at == source.len) {
        return .err(Error{kind: .UnexpectedEnd, offset: at})
    }
    code: u8 = source[at]
    if (code == 117) {
        high: usize = try hex_unit(source, at + 1)
        end: usize = at + 5
        if (high < 55296 || high > 57343) {
            return .ok(Escape{end: end, point: high})
        }
        if (high >= 56320) {
            return .err(Error{kind: .InvalidEscape, offset: slash})
        }
        if (end == source.len) {
            return .err(Error{kind: .UnexpectedEnd, offset: end})
        }
        if (source[end] != 92) {
            return .err(Error{kind: .InvalidEscape, offset: end})
        }
        if (end + 1 == source.len) {
            return .err(Error{kind: .UnexpectedEnd, offset: end + 1})
        }
        if (source[end + 1] != 117) {
            return .err(Error{kind: .InvalidEscape, offset: end + 1})
        }
        low: usize = try hex_unit(source, end + 2)
        if (low < 56320 || low > 57343) {
            return .err(Error{kind: .InvalidEscape, offset: end})
        }
        return .ok(Escape{end: end + 6, point: 65536 + (high - 55296) * 1024 + low - 56320})
    }
    var byte: u8 = code
    if (code == 98) {
        byte = 8
    } else if (code == 102) {
        byte = 12
    } else if (code == 110) {
        byte = 10
    } else if (code == 114) {
        byte = 13
    } else if (code == 116) {
        byte = 9
    } else if (code != 34 && code != 47 && code != 92) {
        return .err(Error{kind: .InvalidEscape, offset: at})
    }
    return .ok(Escape{end: at + 1, point: byte as usize})
}

hex_unit(source: view []u8, at: usize) -> result[usize, Error] {
    var point: usize = 0
    var index: usize = 0
    for (index < 4) {
        pos: usize = at + index
        if (pos == source.len) {
            return .err(Error{kind: .UnexpectedEnd, offset: pos})
        }
        byte: u8 = source[pos]
        var nibble: usize = 0
        if (digit(byte)) {
            nibble = (byte - 48) as usize
        } else if (byte >= 65 && byte <= 70) {
            nibble = (byte - 65) as usize + 10
        } else if (byte >= 97 && byte <= 102) {
            nibble = (byte - 97) as usize + 10
        } else {
            return .err(Error{kind: .InvalidEscape, offset: pos})
        }
        point = point * 16 + nibble
        index += 1
    }
    return .ok(point)
}

scalar_width(point: usize) -> usize {
    if (point < 128) { return 1 }
    if (point < 2048) { return 2 }
    if (point < 65536) { return 3 }
    return 4
}

write_scalar(output: edit []u8, start: usize, point: usize, width: usize) {
    var remaining: usize = point
    var index: usize = width - 1
    for (index != 0) {
        output[start + index] = octet(128 + remaining % 64)
        remaining /= 64
        index -= 1
    }
    lead: usize = if (width == 4) {240} else if (width == 3) {224} else if (width == 2) {192} else {0}
    output[start] = octet(lead + remaining)
}

octet(byte: usize) -> u8 {
    // write_scalar derives a single octet from a validated Unicode scalar.
    value: i64 = switch (num.i64_from_usize(byte)) {
        case .ok(value): { value }
        case .err(_): {
            assert(false)
            0
        }
    }
    return switch (num.u8_from_i64(value)) {
        case .ok(value): { value }
        case .err(_): {
            assert(false)
            0
        }
    }
}
