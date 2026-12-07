module records;

@repr(C)
struct FairyShortID {
    u8[3] bytes;
    u8 kind;
}

@repr(C)
struct FairyDigest {
    u8[32] bytes;
    u32 generation;
}

@repr(C)
struct FairyDigestEnvelope {
    FairyDigest digest;
    u8 format;
}

fn FairyShortID replace_kind(FairyShortID value, u8 kind) {
    return FairyShortID { .bytes = value.bytes, .kind = kind };
}

fn FairyDigestEnvelope wrap(FairyDigest value, u8 format) {
    let u8[32] bytes = value.bytes;
    let FairyDigest copy = FairyDigest { .bytes = bytes, .generation = value.generation };
    return FairyDigestEnvelope { .digest = copy, .format = format };
}
