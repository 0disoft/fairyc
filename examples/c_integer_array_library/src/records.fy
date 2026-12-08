module records;

@repr(C)
struct FairyWords {
    u16[3] words;
    u16 marker;
}

@repr(C)
struct FairyReadings {
    i32[3] values;
    u8 flags;
}

@repr(C)
struct FairyBatch {
    FairyReadings readings;
    FairyWords words;
    u8 version;
}

fn FairyWords replace_marker(FairyWords value, u16 marker) {
    let u16[3] words = value.words;
    return FairyWords { .words = words, .marker = marker };
}

fn FairyReadings replace_flags(FairyReadings value, u8 flags) {
    let i32[3] values = value.values;
    return FairyReadings { .values = values, .flags = flags };
}

fn FairyBatch wrap(FairyReadings readings, FairyWords words, u8 version) {
    return FairyBatch { .readings = readings, .words = words, .version = version };
}
