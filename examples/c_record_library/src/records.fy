module records;

@repr(C)
struct FairyPair {
    u32 first;
    u32 second;
}

@repr(C)
struct FairyWordPair {
    i64 signed_word;
    u64 unsigned_word;
}

@repr(C)
struct FairyPacket {
    u8 tag;
    u64 bits;
    i32 delta;
}

fn FairyPair swap(FairyPair pair) {
    return FairyPair { .first = pair.second, .second = pair.first };
}

fn FairyWordPair words(i64 signed_word, u64 unsigned_word) {
    return FairyWordPair { .signed_word = signed_word, .unsigned_word = unsigned_word };
}

fn FairyPacket update(FairyPacket packet, FairyWordPair parts, u8 tag) {
    return FairyPacket { .tag = tag, .bits = parts.unsigned_word, .delta = packet.delta };
}

fn i64 signed_value(FairyWordPair parts) {
    return parts.signed_word;
}

fn i32 identity(i32 value) {
    return value;
}
