
// A single numeric ABI 5 cell. Wire data is always low word first.
export class Cell {
    #bits;
    constructor(signed) {
        if (typeof signed !== "bigint" || BigInt.asIntN(64, signed) !== signed)
            throw new TypeError("expected a signed i64 BigInt");
        this.#bits = signed;
        Object.freeze(this);
    }
    static fromWords(low, high) {
        if (!Number.isInteger(low) || low < 0 || low > 0xffffffff ||
            !Number.isInteger(high) || high < 0 || high > 0xffffffff)
            throw new RangeError("expected two unsigned 32-bit words");
        return new Cell(BigInt.asIntN(64, (BigInt(high) << 32n) | BigInt(low)));
    }
    static fromBytes(bytes) {
        if (!(bytes instanceof Uint8Array) || bytes.byteLength !== 8)
            throw new TypeError("expected exactly eight cell bytes");
        const view = new DataView(bytes.buffer, bytes.byteOffset, 8);
        return Cell.fromWords(view.getUint32(0, true), view.getUint32(4, true));
    }
    get i64() { return this.#bits; }
    get low() { return Number(BigInt.asUintN(32, this.#bits)); }
    get high() { return Number(BigInt.asUintN(32, this.#bits >> 32n)); }
    toBytes() {
        const view = new DataView(new ArrayBuffer(8));
        view.setBigInt64(0, this.#bits, true);
        return new Uint8Array(view.buffer);
    }
}
