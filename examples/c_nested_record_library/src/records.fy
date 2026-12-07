module records;

@repr(C)
struct FairyWords {
    u32 low;
    u32 high;
}

@repr(C)
struct FairySmall {
    FairyWords words;
    i64 count;
}

@repr(C)
struct FairyEnvelope {
    u8 tag;
    FairySmall payload;
    i32 delta;
}

fn FairySmall replace_words(FairySmall original, FairyWords words) {
    return FairySmall { .words = words, .count = original.count };
}

fn FairyEnvelope wrap(FairyEnvelope original, FairySmall payload, u8 tag) {
    return FairyEnvelope { .tag = tag, .payload = payload, .delta = original.delta };
}
