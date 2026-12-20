// api and pages are generated from the library build parameters.
export async function inspect(bytes) {
    const module = await WebAssembly.compile(bytes);
    if (WebAssembly.Module.imports(module).length) throw Error("unexpected wasm import");
    const expected = new Map(api.map(name => [name, "function"]));
    expected.set("memory", "memory");
    expected.set("_initialize", "function");
    const runtime = new Map([
        ["__indirect_function_table", "table"],
        ["_emscripten_stack_restore", "function"],
        ["emscripten_stack_get_current", "function"],
    ]);
    for (const {name, kind} of WebAssembly.Module.exports(module)) {
        if ((expected.get(name) ?? runtime.get(name)) !== kind)
            throw Error("unexpected wasm export " + name);
        expected.delete(name);
    }
    if (expected.size) throw Error("missing wasm export " + [...expected.keys()]);

    // The engine has checked the binary. Inspect section boundaries before
    // instantiation so a start function cannot run implicitly.
    let pos = 8;
    function uint() {
        let value = 0, factor = 1, byte;
        do {
            byte = bytes[pos++];
            value += (byte & 127) * factor;
            factor *= 128;
        } while (byte & 128);
        return value;
    }
    while (pos < bytes.length) {
        const id = bytes[pos++];
        const length = uint();
        const end = pos + length;
        if (id === 8) throw Error("unexpected wasm start function");
        if (id === 5 && (uint() !== 1 || uint() !== 1 || uint() !== pages || uint() !== pages))
            throw Error("expected one fixed, unshared wasm32 memory");
        pos = end;
    }
    return module;
}

export async function load(url = new URL("./fairyc.wasm", import.meta.url)) {
    const response = await fetch(url);
    if (!response.ok) throw Error("wasm fetch failed " + response.status);
    const module = await inspect(new Uint8Array(await response.arrayBuffer()));
    const {exports} = await WebAssembly.instantiate(module);
    exports._initialize();
    return Object.freeze(Object.fromEntries(api.map(name => [name, exports[name]])));
}
