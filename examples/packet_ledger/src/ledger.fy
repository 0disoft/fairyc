module ledger;

fn bool checksum_valid(ref u8[] packet, usize end) {
    var i32 sum = 0;
    for (var usize i = 0; i < end; i += 1) {
        sum += packet[i] as i32;
    }
    return sum % 251 == (packet[end] as i32);
}

fn i32 sum_records(ref u8[] packet, usize count) {
    var usize offset = 4;
    var u8 previous_id = 0;
    var i32 total = 0;
    for (var usize i = 0; i < count; i += 1) {
        let u8 id = packet[offset];
        if (id <= previous_id) { return -4; }
        let i32 quantity = packet[offset + 1] as i32;
        if (quantity == 0) { return -5; }
        let i32 price = (packet[offset + 2] as i32) + 256 * (packet[offset + 3] as i32);
        total += quantity * price;
        previous_id = id;
        offset += 4;
    }
    return total;
}

pub fn i32 parse(ref u8[] packet) {
    let usize length = packet.len;
    if (length > 261) { return -2; }
    if (length < 5) { return -1; }
    if (packet[0] != 70 || packet[1] != 66 || packet[2] != 1) { return -1; }
    let usize count = packet[3] as usize;
    if (count > 64 || length != 5 + 4 * count) { return -2; }
    if (!checksum_valid(packet, length - 1)) { return -3; }
    return sum_records(packet, count);
}
