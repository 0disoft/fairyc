module tests::ledger;

import ledger as ledger;

@test
fn void sums_little_endian_price_and_accepts_empty_ledger() {
    let u8[9] packet = [70, 66, 1, 1, 1, 2, 2, 1, 144];
    let u8[5] empty = [70, 66, 1, 0, 137];
    assert(ledger::parse(ref packet) == 516);
    assert(ledger::parse(ref empty) == 0);
}

@test
fn void handles_maximum_record_count_and_price() {
    var u8[261] packet = [0; 261];
    packet[0] = 70;
    packet[1] = 66;
    packet[2] = 1;
    packet[3] = 64;
    var u8 id = 1;
    for (var usize record = 0; record < 64; record += 1) {
        let usize offset = 4 + 4 * record;
        packet[offset] = id;
        packet[offset + 1] = 255;
        packet[offset + 2] = 255;
        packet[offset + 3] = 255;
        id += 1;
    }
    packet[260] = 37;
    assert(ledger::parse(ref packet) == 1069531200);
}

@test
fn void rejects_short_header_and_wrong_version() {
    let u8[4] short = [70, 66, 1, 0];
    let u8[5] wrong_version = [70, 66, 2, 0, 138];
    assert(ledger::parse(ref short) == -1);
    assert(ledger::parse(ref wrong_version) == -1);
}

@test
fn void rejects_bad_lengths_and_excess_records() {
    let u8[5] missing_record = [70, 66, 1, 1, 138];
    let u8[5] excess_records = [70, 66, 1, 65, 202];
    let u8[262] oversized = [0; 262];
    assert(ledger::parse(ref missing_record) == -2);
    assert(ledger::parse(ref excess_records) == -2);
    assert(ledger::parse(ref oversized) == -2);
}

@test
fn void rejects_bad_checksum_before_record_errors() {
    let u8[9] packet = [70, 66, 1, 1, 1, 0, 2, 0, 0];
    assert(ledger::parse(ref packet) == -3);
}

@test
fn void rejects_zero_duplicate_and_descending_ids() {
    let u8[9] zero = [70, 66, 1, 1, 0, 1, 2, 0, 141];
    let u8[13] duplicate = [70, 66, 1, 2, 1, 1, 2, 0, 1, 1, 3, 0, 148];
    let u8[13] descending = [70, 66, 1, 2, 2, 1, 2, 0, 1, 1, 3, 0, 149];
    assert(ledger::parse(ref zero) == -4);
    assert(ledger::parse(ref duplicate) == -4);
    assert(ledger::parse(ref descending) == -4);
}

@test
fn void rejects_zero_quantity() {
    let u8[9] packet = [70, 66, 1, 1, 1, 0, 2, 0, 141];
    assert(ledger::parse(ref packet) == -5);
}
