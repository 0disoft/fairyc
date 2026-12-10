module main;

import std::bytes as bytes;
import std::json as json;
import std::vec as vec;

fn u8 token_kind(json::TokenKind kind) {
    return switch (kind) {
        case .ObjectStart: { 1 }
        case .ObjectEnd: { 2 }
        case .ArrayStart: { 3 }
        case .ArrayEnd: { 4 }
        case .String: { 5 }
        case .Number: { 6 }
        case .True: { 7 }
        case .False: { 8 }
        case .Null: { 9 }
    };
}

fn u8 error_kind(json::ErrorKind kind) {
    return switch (kind) {
        case .Syntax: { 1 }
        case .UnexpectedEnd: { 2 }
        case .InvalidEscape: { 3 }
        case .InvalidUTF8: { 4 }
        case .ByteLimit: { 5 }
        case .TokenLimit: { 6 }
        case .DepthLimit: { 7 }
        case .SourceLength: { 8 }
        case .OutputTooSmall: { 9 }
    };
}

fn json::Limits limits(usize bytes, usize tokens, usize depth) {
    return json::Limits{.max_bytes = bytes, .max_tokens = tokens, .max_depth = depth};
}

fn json::Cursor begin(ref u8[] source, json::Limits budget) {
    return switch (json::start(source, budget)) {
        case .ok(cursor): { cursor }
        case .err(_): { assert(false); return begin(source, budget); }
    };
}

fn Option<json::Token> step(ref mut json::Cursor cursor, ref u8[] source) {
    return switch (json::next(cursor, source)) {
        case .ok(token): { token }
        case .err(_): { assert(false); .none }
    };
}

fn void expect_token(ref mut json::Cursor cursor, ref u8[] source, u8 kind, usize start, usize end) {
    switch (step(cursor, source)) {
        case .some(token): {
            assert(token_kind(token.kind) == kind && token.start == start && token.end == end);
        }
        case .none: { assert(false); }
    };
}

fn void expect_end(ref mut json::Cursor cursor, ref u8[] source) {
    switch (step(cursor, source)) {
        case .some(_): { assert(false); }
        case .none: {}
    };
}

fn void valid_tokens() {
    let ref u8[] source = b" \t{\"key\":[-12.5e+2,true,false,null,{},[]],\"key\":\"\\uD834\\uDD1E\"}\r\n";
    var json::Cursor cursor = begin(source, limits(source.len, 15, 3));
    expect_token(ref mut cursor, source, 1, 2, 3);
    expect_token(ref mut cursor, source, 5, 3, 8);
    expect_token(ref mut cursor, source, 3, 9, 10);
    expect_token(ref mut cursor, source, 6, 10, 18);
    expect_token(ref mut cursor, source, 7, 19, 23);
    expect_token(ref mut cursor, source, 8, 24, 29);
    expect_token(ref mut cursor, source, 9, 30, 34);
    expect_token(ref mut cursor, source, 1, 35, 36);
    expect_token(ref mut cursor, source, 2, 36, 37);
    expect_token(ref mut cursor, source, 3, 38, 39);
    expect_token(ref mut cursor, source, 4, 39, 40);
    expect_token(ref mut cursor, source, 4, 40, 41);
    expect_token(ref mut cursor, source, 5, 42, 47);
    expect_token(ref mut cursor, source, 5, 48, 62);
    expect_token(ref mut cursor, source, 2, 62, 63);
    expect_end(ref mut cursor, source);
    expect_end(ref mut cursor, source);

    var vec::Vec<u8> storage = vec::empty<u8>();
    assert(vec::push<u8>(ref mut storage, 7).is_ok);
    assert(vec::len<u8>(ref storage) == 1);
}

fn void expect_start_error(ref u8[] source, json::Limits budget, u8 kind, usize offset) {
    switch (json::start(source, budget)) {
        case .ok(_): { assert(false); }
        case .err(error): { assert(error_kind(error.kind) == kind && error.offset == offset); }
    };
}

fn void expect_next_error(ref mut json::Cursor cursor, ref u8[] source, u8 kind, usize offset) {
    switch (json::next(cursor, source)) {
        case .ok(_): { assert(false); }
        case .err(error): { assert(error_kind(error.kind) == kind && error.offset == offset); }
    };
}

fn void reject(ref u8[] source, usize accepted, u8 kind, usize offset) {
    var json::Cursor cursor = begin(source, limits(source.len, 32, 3));
    var usize index = 0;
    while (index < accepted) {
        switch (step(ref mut cursor, source)) {
            case .some(_): {}
            case .none: { assert(false); }
        };
        index += 1;
    }
    expect_next_error(ref mut cursor, source, kind, offset);
    expect_next_error(ref mut cursor, source, kind, offset);
}

fn void syntax_errors() {
    reject(b"", 0, 2, 0);
    reject(b"true false", 1, 1, 5);
    reject(b"[1,]", 2, 1, 3);
    reject(b"{\"a\":0,}", 3, 1, 7);
    reject(b"{\"a\" 0}", 2, 1, 5);
    reject(b"{\"a\":}", 2, 1, 5);
    reject(b"[1 2]", 2, 1, 3);
    reject(b"{", 1, 2, 1);
    reject(b"[nul", 1, 2, 4);
    reject(b"[trXe]", 1, 1, 3);
    reject(b"01", 0, 1, 1);
    reject(b"1.", 0, 2, 2);
    reject(b"1e+]", 0, 1, 3);
    reject(b"-", 0, 2, 1);
    reject(b"\"\x09\"", 0, 1, 1);
    reject(b"\"\\", 0, 2, 2);
    reject(b"\"\\u12", 0, 2, 5);
    reject(b"\"\\u12x4\"", 0, 3, 5);
    reject(b"\"\\uD800\"", 0, 3, 7);
    reject(b"\"\\uDC00\"", 0, 3, 1);
    reject(b"\"\\uD800\\u0041\"", 0, 3, 7);
    expect_start_error(b"\"\xc2\"", limits(3, 1, 0), 4, 1);
    expect_start_error(b"\"a\xf0\x9f", limits(4, 1, 0), 4, 2);
    expect_start_error(b"\"\xff\"", limits(2, 1, 0), 5, 2);
}

fn void budgets() {
    let ref u8[] source = b"[0]";
    var json::Cursor cursor = begin(source, limits(3, 2, 1));
    expect_next_error(ref mut cursor, b"", 8, 0);
    expect_token(ref mut cursor, source, 3, 0, 1);
    expect_token(ref mut cursor, source, 6, 1, 2);
    expect_next_error(ref mut cursor, source, 6, 2);
    var json::Cursor none = begin(b"0", limits(1, 0, 0));
    expect_next_error(ref mut none, b"0", 6, 0);
    var json::Cursor scalar = begin(b"-0", limits(2, 1, 0));
    expect_token(ref mut scalar, b"-0", 6, 0, 2);
    expect_end(ref mut scalar, b"-0");
    let ref u8[] nested = b"[[]]";
    var json::Cursor limited = begin(nested, limits(4, 4, 1));
    expect_token(ref mut limited, nested, 3, 0, 1);
    expect_next_error(ref mut limited, nested, 7, 1);
    expect_start_error(b"0", limits(1, 1, json::depth_capacity() + 1), 7, 0);

    var u8[128] deep = [0; 128];
    var usize index = 0;
    while (index < 64) {
        deep[index] = 91;
        deep[64 + index] = 93;
        index += 1;
    }
    var json::Cursor deepest = begin(ref deep, limits(128, 128, json::depth_capacity()));
    index = 0;
    while (index < 128) {
        let u8 kind = if (index < 64) {3} else {4};
        expect_token(ref mut deepest, ref deep, kind, index, index + 1);
        index += 1;
    }
    expect_end(ref mut deepest, ref deep);
}

fn void decoded(ref u8[] source, ref u8[] expected) {
    var u8[30] output = [90; 30];
    switch (json::decode_string(source, ref mut output)) {
        case .err(_): { assert(false); }
        case .ok(written): {
            assert(written == expected.len);
            let ref u8[] data = ref output;
            assert(bytes::equal(data[..written], expected));
            assert(output[written] == 90);
        }
    };
}

fn void decode_rejected(ref u8[] source, u8 kind, usize offset) {
    var u8[2] output = [90; 2];
    switch (json::decode_string(source, ref mut output)) {
        case .err(error): { assert(error_kind(error.kind) == kind && error.offset == offset); }
        case .ok(_): { assert(false); }
    };
    assert(bytes::equal(ref output, b"ZZ"));
}

fn void verify_decode_subview(ref u8[] quoted) {
    var u8[7] owner = [90; 7];

    switch (json::decode_string(quoted, ref mut owner[1..5])) {
        case .err(error): { assert(error_kind(error.kind) == 9 && error.offset == 14); }
        case .ok(_): { assert(false); }
    };
    assert(bytes::equal(ref owner, b"ZZZZZZZ"));

    switch (json::decode_string(quoted, ref mut owner[1..6])) {
        case .ok(written): { assert(written == 5); }
        case .err(_): { assert(false); }
    };
    assert(bytes::equal(ref owner, b"ZA\xf0\x9d\x84\x9eZ"));
}

fn void decode_token_into_subview() {
    let ref u8[] source = b"[\"A\\uD834\\uDD1E\"]";
    var json::Cursor cursor = begin(source, limits(source.len, 3, 1));
    expect_token(ref mut cursor, source, 3, 0, 1);
    switch (step(ref mut cursor, source)) {
        case .some(token): {
            assert(token_kind(token.kind) == 5);
            verify_decode_subview(source[token.start..token.end]);
        }
        case .none: { assert(false); }
    };
    expect_token(ref mut cursor, source, 4, 16, 17);
    expect_end(ref mut cursor, source);
}

fn i32 main() {
    valid_tokens();
    syntax_errors();
    budgets();
    decoded(b"\"\"", b"");
    decoded(b"\"\\b\\f\\n\\r\\t\\\"\\\\\\/\"", b"\x08\x0c\x0a\x0d\x09\x22\x5c\x2f");
    decoded(b"\"\\u0000\\u00a2\\u20AC\\uD834\\uDD1E\"", b"\x00\xc2\xa2\xe2\x82\xac\xf0\x9d\x84\x9e");
    decoded(b"\"\xc2\xa2\xe2\x82\xac\xf0\x9d\x84\x9e\"", b"\xc2\xa2\xe2\x82\xac\xf0\x9d\x84\x9e");
    decode_rejected(b"\"ABC\"", 9, 4);
    decode_rejected(b"\"A\\x\"", 3, 3);
    decode_rejected(b"\"A\\u12", 2, 6);
    decode_rejected(b"\"A\xff\"", 4, 2);
    decode_rejected(b"\"A\" ", 1, 3);
    decode_token_into_subview();
    return 0;
}
