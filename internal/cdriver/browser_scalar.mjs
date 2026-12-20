async function openModule(module) {
    const {exports} = await WebAssembly.instantiate(module);
    exports._initialize();
    return Object.freeze(Object.fromEntries(api.map(name => [name, exports[name]])));
}
