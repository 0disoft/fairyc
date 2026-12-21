import {load} from "./fairyc.mjs";

export async function verify(url) {
    const api = await load(url);
    const data = new DataView(new ArrayBuffer(4));
    function bits(x) {
        data.setFloat32(0, x);
        return data.getUint32(0);
    }
    function expect(actual, expected) {
        if (actual !== expected) throw Error(`got ${actual}, expected ${expected}`);
    }
    expect(api.fairy_div(bits(1), bits(-0)) >>> 0, bits(-Infinity));
    expect(api.fairy_div(bits(1), bits(0)) >>> 0, bits(Infinity));
    data.setUint32(0, api.fairy_div(0, 0));
    expect(Number.isNaN(data.getFloat32(0)), true);
    expect(api.fairy_calc(bits(2), bits(3)) >>> 0, bits(-5));
    expect(api.fairy_calc(0x3f800001, 0x3f7fffff), 0);
    for (const n of [16777215, 16777216, 16777217, 16777219, 4294967295]) {
        expect(api.fairy_rounded(n) >>> 0, bits(n));
    }
    for (const n of [-2147483648, -2.75, 0, 2147483520]) {
        expect(api.fairy_signed(bits(n)), Math.trunc(n));
    }
    for (const n of [-0.75, 0, 1.99, 4294967040]) {
        expect(api.fairy_unsigned(bits(n)) >>> 0, Math.trunc(n));
    }
    for (const [fn, values] of [["fairy_signed", [-2147483904, 2147483648]],
                                ["fairy_unsigned", [-1, 4294967296]]]) {
        for (const n of [...values, NaN, Infinity, -Infinity]) {
            const fresh = await load(url);
            try { fresh[fn](bits(n)); }
            catch (error) {
                if (error instanceof WebAssembly.RuntimeError) continue;
                throw error;
            }
            throw Error("missing conversion trap for " + n);
        }
    }
    return "f32 arithmetic, rounding and 10 invalid conversions passed";
}
