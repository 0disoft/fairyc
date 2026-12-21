import {execFileSync} from "node:child_process";
import {readFileSync, writeFileSync} from "node:fs";
import {createHash} from "node:crypto";

function bytes(name, fallback) {
    const value = Number(process.env[name] ?? fallback);
    if (!Number.isSafeInteger(value) || value < 65536 || value > 2147483648 || value % 65536)
        throw RangeError(name + " must be a positive multiple of 65536 bytes, at most 2 GiB");
    return value;
}
const memoryBytes = bytes("FAIRYC_WASM_MEMORY", 16 << 20);
const stackBytes = bytes("FAIRYC_WASM_STACK", 4 << 20);
if (stackBytes >= memoryBytes) throw RangeError("stack must fit inside memory");
const api = ["begin","push","prepare","generation","bound","event","tick","roundtrip","inputs","outputs","capacity","batch"].map(s => "fairy_"+s);
const stackAPI = ["emscripten_stack_init", "emscripten_stack_get_free", "emscripten_stack_get_base",
    "emscripten_stack_get_end", "emscripten_stack_get_current", "__set_stack_limits"];
const args = ["-O1","-fno-inline","-std=gnu11","host.c","abi5_runtime.c","stage0_text_view.c",
    "--no-entry","-sSTANDALONE_WASM=1","-sWASM_BIGINT=1","-sALLOW_MEMORY_GROWTH=0",
    "-Wl,--stack-first","-sSTACK_OVERFLOW_CHECK=2",
    "-sINITIAL_MEMORY="+memoryBytes,"-sSTACK_SIZE="+stackBytes,"-sEXPORTED_FUNCTIONS=_"+api.join(",_"),
    "-o","fairyc.wasm"];
execFileSync("emcc", args, {stdio:"inherit"});
const read = name => readFileSync(name,"utf8");
const pages = memoryBytes / 65536;
writeFileSync("fairyc.mjs", `const api=${JSON.stringify([...api,...stackAPI])}, pages=${pages}, maxPages=${pages}, stackBytes=${stackBytes};\n` +
    read("inspect.mjs") + "\n" + read("session.mjs"));
const {inspect} = await import("./fairyc.mjs");
const m = await inspect(readFileSync("fairyc.wasm"));
const sha256 = {};
for (const file of ["engine.c","host.c","abi5_runtime.c","stage0_text_view.c","fairyc.wasm","fairyc.mjs","worker.mjs","client.mjs","movement.mjs"])
    sha256[file] = createHash("sha256").update(readFileSync(file)).digest("hex");
writeFileSync("build.json", JSON.stringify({target:"wasm32-unknown-emscripten",emcc:"3.1.69",
    compiledSDK:read("sdk.instance").trim(), engineSHA256:read("engine.sha256").trim(), language:21, sdk:"2.0.0", memoryBytes, stackBytes, args,
    imports: WebAssembly.Module.imports(m), exports:WebAssembly.Module.exports(m), sha256}, null, 2)+"\n");
