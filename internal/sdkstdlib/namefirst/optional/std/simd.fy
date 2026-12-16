/// Active bytes for one scalable chunk, including the last partial chunk.
export chunk_len(remaining: usize) -> usize {
    width := simd.lanes_u8()
    if remaining < width { return remaining }
    return width
}

export brighten(data: edit []u8, amount: u8) {
    simd.add_sat_bytes(data, amount)
}
