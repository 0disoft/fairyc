// Only pass a completed, successful result in x0,y0,x1,y1,... order.
// The caller owns scratch and can reuse it after the synchronous submission.
export function applyCells(session, cells, scratch, expected = session.frame()) {
    if (!(cells instanceof Uint8Array) || !(scratch instanceof Int32Array) ||
        cells.byteLength !== expected.bytes || scratch.length !== expected.bytes / 8 ||
        cells.buffer === scratch.buffer)
        throw RangeError("expected two separate i64 cells per sprite and matching i32 scratch");
    const view = new DataView(cells.buffer, cells.byteOffset, cells.byteLength);
    for (let i = 0; i < scratch.length; i++) {
        const value = view.getBigInt64(8 * i, true);
        if (value < -2147483648n || value > 2147483647n)
            throw RangeError("coordinate outside i32 at cell " + i);
        scratch[i] = Number(value);
    }
    return session.applyPositions(scratch, expected);
}
