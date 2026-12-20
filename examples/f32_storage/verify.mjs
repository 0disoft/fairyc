import {load} from "./fairyc.mjs";

export async function verify(url) {
    const {fairy_sample} = await load(url);
    for (const word of [0, 0x80000000, 1, 0x40c80000, 0x7f800000, 0x7fc12345]) {
        const expected = [0x3fa00000, word, 0x40600000];
        for (const [index, bits] of expected.entries()) {
            if ((fairy_sample(index, word) >>> 0) !== bits) throw Error("bad word at " + index);
        }
    }
    try { fairy_sample(3, 0); }
    catch (error) {
        if (error instanceof WebAssembly.RuntimeError) return "18 words and bounds passed";
        throw error;
    }
    throw Error("missing bounds trap");
}
