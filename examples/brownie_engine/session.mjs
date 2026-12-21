async function openModule(module) {
    const {exports: e} = await WebAssembly.instantiate(module);
    e._initialize();
    const generation = () => e.fairy_generation() >>> 0;
    const diagnostic = () => ({error:e.fairy_event(4) >>> 0, offset:e.fairy_event(3) >>> 0});
    function prepare(text, fuel) {
        if (typeof text !== "string" || text.length > 65536 ||
            !Number.isInteger(fuel) || fuel < 1 || fuel > 16000000) throw RangeError("invalid source or fuel");
        const bytes = new TextEncoder().encode(text);
        if (bytes.length > e.fairy_begin()) throw RangeError("source exceeds 65536 bytes");
        for (let i=0; i<bytes.length; i++)
            if (e.fairy_push(bytes[i]) !== i+1) throw Error("source copy failed");
        const status = e.fairy_prepare(fuel);
        return {status, generation:generation(), bound:e.fairy_bound(), ...diagnostic()};
    }
    function tick(plan, x, dx) {
        if (!Number.isInteger(plan) || plan <= 0 || plan > 0xffffffff ||
            (x|0)!==x || (dx|0)!==dx) throw RangeError("expected generation and two i32 cells");
        const status = e.fairy_tick(plan, x, dx);
        if (status) throw Error("tick rejected: " + status);
        const {error, offset} = diagnostic();
        const value = e.fairy_event(0);
        if (!error && e.fairy_event(1) !== (value >> 31)) throw Error("noncanonical i32");
        return {outcome:error === 40 ? "fail" : error ? "trap" : "return",
            x:error ? x : value, error, offset, fuel_used:e.fairy_event(2), generation:generation()};
    }
    function roundtrip(value) {
        if (typeof value !== "bigint" || BigInt.asIntN(64,value)!==value) throw RangeError("expected i64");
        return e.fairy_roundtrip(value);
    }
    return Object.freeze({prepare, tick, roundtrip});
}
