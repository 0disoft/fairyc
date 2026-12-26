// Frozen v1 path for the original 21 and 24 reviews only.
import assert from "node:assert/strict";
export function legacy({text,write,base,api,scalar,memoryBytes,stackBytes}) {
const stackAPI=["emscripten_stack_init","emscripten_stack_get_free","emscripten_stack_get_base",
    "emscripten_stack_get_end","emscripten_stack_get_current","__set_stack_limits"];
    let loader=text("browser_loader.mjs");
    if(scalar) {
        for(const [from,to] of [["./fairyc.wasm","./scalar.wasm"],["export async function load(","async function loadVerifiedModule("],
            ["return openModule(module);","return module;"]]) {
            assert.equal(loader.split(from).length,2,"unexpected loader at "+from);
            loader=loader.replace(from,to);
        }
        loader+="\n"+text("typed-cells.mjs");
    }
    const pages=memoryBytes/65536;
    write(base+".mjs","const api="+JSON.stringify([...api,...stackAPI])+", pages="+pages+", maxPages="+pages+
        ", stackBytes="+stackBytes+";\n"+loader+"\n"+text(scalar?"scalar-session.js":"session.mjs"));
}
