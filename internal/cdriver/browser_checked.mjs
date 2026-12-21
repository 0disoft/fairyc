
// Called after WebAssembly.compile and import rejection. In this subset all
// function indices refer directly to entries in the function section.
function checkSignatures(bytes) {
    let pos = 8, end = bytes.length;
    const types = [], functions = [], exports = new Map();
    function byte() {
        if (pos >= end) throw Error("truncated Wasm section");
        return bytes[pos++];
    }
    function uint() {
        let n = 0;
        for (let scale = 1; scale <= 2**28; scale *= 128) {
            const b = byte();
            n += (b & 127) * scale;
            if (b < 128) return n;
        }
        throw Error("invalid Wasm index");
    }
    function vector() {
        const size = uint();
        if (size > end - pos) throw Error("invalid Wasm type vector");
        const start = pos;
        pos += size;
        return bytes.subarray(start,pos);
    }
    const decoder = new TextDecoder("utf-8", {fatal:true});
    while (pos < bytes.length) {
        end = bytes.length;
        const section = byte(), size = uint();
        end = pos + size;
        if (end > bytes.length) throw Error("invalid Wasm section size");
        if (section === 1) {
            for (let n = uint(); n; n--) {
                if (byte() !== 0x60) throw Error("unsupported Wasm type");
                types.push([vector(),vector()]);
            }
        } else if (section === 3) {
            for (let n = uint(); n; n--) functions.push(uint());
        } else if (section === 7) {
            for (let n = uint(); n; n--) {
                const name = decoder.decode(vector()), kind = byte(), index = uint();
                if (kind === 0) exports.set(name,index);
            }
        } else pos = end;
        if (pos !== end) throw Error("unsupported Wasm section");
    }
    const word = t => t === "i64" || t === "u64" ? 0x7e : 0x7f;
    for (const {symbol,parameters,result} of [...signatures,{symbol:"_initialize",parameters:[],result:null}]) {
        const type = types[functions[exports.get(symbol)]];
        if (!type || type[0].length !== parameters.length ||
            parameters.some((t,i)=>word(t)!==type[0][i]) ||
            type[1].length !== (result ? 1 : 0) || (result && type[1][0] !== word(result)))
            throw Error("Wasm signature mismatch: " + symbol);
    }
}

export async function inspectChecked(input) {
    if (!(input instanceof Uint8Array)) throw TypeError("expected Wasm bytes");
    const bytes = new Uint8Array(input);
    const module = await inspect(bytes);
    checkSignatures(bytes);
    const hash = new Uint8Array(await crypto.subtle.digest("SHA-256",bytes));
    if (Array.from(hash, b=>b.toString(16).padStart(2,"0")).join("") !== wasmDigest)
        throw Error("Wasm digest mismatch");
    return module;
}

function checkedArgument(type,value) {
    if (type === "i64" || type === "u64") {
        if (typeof value !== "bigint") throw TypeError("expected " + type + " BigInt");
        const exact = type === "i64" ? BigInt.asIntN : BigInt.asUintN;
        if (exact(64,value) !== value) throw RangeError(type + " out of range");
        return;
    }
    if (!Number.isInteger(value)) throw TypeError("expected integer " + type);
    const signed = type.startsWith("i");
    const bits = type === "f32-bits" ? 32 : Number(type.slice(1));
    const limit = 2**(signed ? bits-1 : bits);
    if (value < (signed ? -limit : 0) || value >= limit) throw RangeError(type + " out of range");
}

export async function loadChecked(url = new URL("./fairyc.wasm",import.meta.url)) {
    const response = await fetch(url);
    if (!response.ok) throw Error("wasm fetch failed " + response.status);
    const module = await inspectChecked(new Uint8Array(await response.arrayBuffer()));
    const raw = await openModule(module);
    if (frameSession) return raw;
    return Object.freeze(Object.fromEntries(signatures.map(({symbol,parameters,result}) =>
        [symbol,(...args)=>{
            if (args.length !== parameters.length) throw TypeError(symbol + " expects " + parameters.length + " arguments");
            parameters.forEach((type,i)=>checkedArgument(type,args[i]));
            const value = raw[symbol](...args);
            if (result === "u32" || result === "f32-bits") return value >>> 0;
            if (result === "u64") return BigInt.asUintN(64,value);
            return value;
        }])));
}
