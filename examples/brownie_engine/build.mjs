import {verifyArchive} from "./archive.mjs";
import {execFileSync} from "node:child_process";
import {existsSync, readFileSync, writeFileSync} from "node:fs";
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

const mode = process.argv[2] ?? "source";
if (process.argv.length > 3 || !["source","archive"].includes(mode))
    throw Error("expected source or archive");
const read = name => readFileSync(name,"utf8");
const hash = name => createHash("sha256").update(readFileSync(name)).digest("hex");
const profile = JSON.parse(read("engine-profile.json"));
if (profile.schema !== "fairyc.brownie-engine/v1" ||
    profile.engineSHA256 !== read("engine.sha256").trim() ||
    profile.compiledSDK !== read("sdk.instance").trim())
    throw Error("inconsistent engine profile");
for (const [name, expected] of Object.entries(profile.inputs)) {
    if (hash(name) !== expected) throw Error("unreviewed link input: " + name);
}
const version = execFileSync("emcc",["--version"],{encoding:"utf8"}).split("\n")[0];
if (!version.startsWith("emcc ") || !version.split(/\s+/).includes(profile.emcc))
    throw Error("expected emcc " + profile.emcc);
const api = profile.exports;
const stackAPI = ["emscripten_stack_init", "emscripten_stack_get_free", "emscripten_stack_get_base",
    "emscripten_stack_get_end", "emscripten_stack_get_current", "__set_stack_limits"];
const compile = [], archiveArgs = [], archive = "libbrownie_move.a";
let inputs = [...profile.compileFlags, ...profile.sources];
if (mode === "archive") {
    // ar can retain unrelated members when updating an existing archive.
    if (existsSync(archive)) throw Error("archive output already exists");
    const objects = profile.sources.map(name => name.replace(/\.c$/, ".o"));
    for (const [i, file] of profile.sources.entries()) {
        const command = [...profile.compileFlags, "-c",file,"-o",objects[i]];
        execFileSync("emcc",command,{stdio:"inherit"});
        compile.push(command);
    }
    archiveArgs.push("rcsD",archive,...objects);
    execFileSync("emar",archiveArgs,{stdio:"inherit"});
    verifyArchive(archive,objects,profile);
    inputs = [archive];
}
const args = [...inputs,...profile.linkFlags,
    "-sINITIAL_MEMORY="+memoryBytes,"-sSTACK_SIZE="+stackBytes,"-sEXPORTED_FUNCTIONS=_"+api.join(",_"),
    "-o","fairyc.wasm"];
execFileSync("emcc", args, {stdio:"inherit"});
const pages = memoryBytes / 65536;
writeFileSync("fairyc.mjs", `const api=${JSON.stringify([...api,...stackAPI])}, pages=${pages}, maxPages=${pages}, stackBytes=${stackBytes};\n` +
    read("inspect.mjs") + "\n" + read("session.mjs"));
const {inspect} = await import("./fairyc.mjs");
const m = await inspect(readFileSync("fairyc.wasm"));
const sha256 = {...profile.inputs};
for (const file of ["engine-profile.json","fairyc.wasm","fairyc.mjs","worker.mjs","client.mjs","movement.mjs"])
    sha256[file] = hash(file);
if (mode === "archive") sha256[archive] = hash(archive);
const {target,emcc,compiledSDK,engineSHA256,language,sdk} = profile;
writeFileSync("build.json", JSON.stringify({target,emcc,compiledSDK,engineSHA256,language,sdk,
    engineVersion:profile.version,mode,compile,archiveArgs,memoryBytes,stackBytes,args,
    imports:WebAssembly.Module.imports(m), exports:WebAssembly.Module.exports(m), sha256}, null, 2)+"\n");
