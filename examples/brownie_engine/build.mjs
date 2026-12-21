import {execFileSync} from "node:child_process";
import {readFileSync, writeFileSync} from "node:fs";
import {createHash} from "node:crypto";
const api = ["begin","push","prepare","generation","bound","event","tick","roundtrip"].map(s => "fairy_"+s);
const args = ["-O1","-fno-inline","-std=gnu11","host.c","abi5_runtime.c","stage0_text_view.c",
    "--no-entry","-sSTANDALONE_WASM=1","-sWASM_BIGINT=1","-sALLOW_MEMORY_GROWTH=0",
    "-sINITIAL_MEMORY=16777216","-sSTACK_SIZE=4194304","-sEXPORTED_FUNCTIONS=_"+api.join(",_"),
    "-o","fairyc.wasm"];
execFileSync("emcc", args, {stdio:"inherit"});
const read = name => readFileSync(name,"utf8");
writeFileSync("fairyc.mjs", `const api=${JSON.stringify(api)}, pages=256, maxPages=256;\n` +
    read("inspect.mjs") + "\n" + read("session.mjs"));
const {inspect} = await import("./fairyc.mjs");
const m = await inspect(readFileSync("fairyc.wasm"));
const sha256 = {};
for (const file of ["engine.c","host.c","abi5_runtime.c","stage0_text_view.c","fairyc.wasm","fairyc.mjs"])
    sha256[file] = createHash("sha256").update(readFileSync(file)).digest("hex");
writeFileSync("build.json", JSON.stringify({target:"wasm32-unknown-emscripten",emcc:"3.1.69",
    engineSHA256:read("engine.sha256").trim(), language:21, sdk:"2.0.0", memoryBytes:16777216, stackBytes:4194304, args,
    imports: WebAssembly.Module.imports(m), exports:WebAssembly.Module.exports(m), sha256}, null, 2)+"\n");
