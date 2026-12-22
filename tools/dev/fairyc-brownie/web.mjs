import {execFileSync as run} from "node:child_process";
import {readFileSync as read,writeFileSync as write,copyFileSync as copy,mkdirSync,readdirSync} from "node:fs";
import {createHash} from "node:crypto";
import assert from "node:assert/strict";
import {verifyArchive} from "./archive.mjs";

const hash=file=>createHash("sha256").update(read(file)).digest("hex");
const text=file=>read(file,"utf8");
const baseReview=JSON.parse(text("base.json")), selected=JSON.parse(text("review.json"));
if(selected.schema==="fairyc.brownie-web-overlay/v1") assert.equal(selected.base,hash("base.json"));
const review={...baseReview,...selected}, profile=JSON.parse(text("engine-profile.json"));
const target=JSON.parse(text("target.json"));
for(const key of ["engineSHA256","target","language","sdk","emcc","compileFlags","linkFlags","exports"]) {
    assert.deepEqual(profile[key],review[key],key);
    assert.deepEqual(target[key],baseReview[key],key);
}
for(const key of ["memoryBytes","stackBytes","scalarExports"]) assert.deepEqual(target[key],review[key],key);
assert.equal(profile.version,review.version);
assert.equal(profile.compiledSDK,review.compiledSDK);
assert.equal(text("sdk.instance").trim(),review.compiledSDK);
assert.deepEqual(profile.sources,target.sources);
assert.equal(hash("abi5_runtime.c"),review.runtime);
assert.deepEqual(profile.emission.cImports.map(f=>f.symbol),review.symbols);
for(const [file,expected] of Object.entries(profile.inputs)) assert.equal(hash(file),expected,file);
const version=run("emcc",["--version"],{encoding:"utf8"}).split("\n")[0];
assert.ok(version.startsWith("emcc ") && version.split(/\s+/).includes(review.emcc),"expected emcc "+review.emcc);

run("patch",["--batch","--fuzz=0","movement.mjs","movement.patch"]);
mkdirSync("output");
const compile=[];
for (const file of [...profile.sources,"scalar.c"]) {
    const args=[...profile.compileFlags,"-include","brownie_move.h","-c",file,"-o",file.replace(/\.c$/,".o")];
    run("emcc",args);
    compile.push(args);
}
const {memoryBytes,stackBytes,inputBytes}=review;
const stackAPI=["emscripten_stack_init","emscripten_stack_get_free","emscripten_stack_get_base",
    "emscripten_stack_get_end","emscripten_stack_get_current","__set_stack_limits"];
async function link(scalar) {
    const base=scalar?"scalar":"fairyc", api=scalar?review.scalarExports:review.exports;
    const archive=scalar?"scalar.a":"libbrownie_move.a";
    const objects=[scalar?"scalar.o":"host.o","abi5_runtime.o","stage0_text_view.o"];
    const archiveArgs=["rcsD",archive,...objects];
    run("emar",archiveArgs);
    if(!scalar) verifyArchive(archive,objects,profile);
    const args=[archive,...profile.compileFlags,...profile.linkFlags,"-sINITIAL_MEMORY="+memoryBytes,
        "-sSTACK_SIZE="+stackBytes,"-sEXPORTED_FUNCTIONS=_"+api.join(",_"),"-o",base+".wasm"];
    run("emcc",args);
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
    const {inspect}=await import("./"+base+".mjs");
    const module=await inspect(read(base+".wasm"));
    const {exports:e}=await WebAssembly.instantiate(module);
    e.emscripten_stack_init();
    assert.equal(e.emscripten_stack_get_end(),0);
    assert.equal(e.emscripten_stack_get_base(),stackBytes);
    assert.equal(e.emscripten_stack_get_current(),stackBytes);
    assert.equal(e.memory.buffer.byteLength,memoryBytes);
    e.__set_stack_limits(stackBytes,16);
    e._initialize();
    assert.equal(e.fairy_begin(),inputBytes);
    if(scalar) assert.equal(e.bytes_capacity(),inputBytes);
    for(let i=1;i<=inputBytes;i++) assert.equal(e.fairy_push(32),i);
    assert.equal(e.fairy_push(32),0);
    for(const ext of [".wasm",".mjs"]) copy(base+ext,"output/"+base+ext);
    return {archiveArgs,args,imports:WebAssembly.Module.imports(module),exports:WebAssembly.Module.exports(module),
        hostSHA256:hash(scalar?"scalar.c":"host.c")};
}
const movement=await link(false), scalar=await link(true);
for(const file of ["engine-profile.json","libbrownie_move.a","brownie_move.h","worker.mjs","client.mjs","movement.mjs",
    "movement-client.mjs","movement-worker.mjs","deadline.mjs","typed-cells.mjs"]) copy(file,"output/"+file);
const sha256=Object.fromEntries(readdirSync("output").sort().map(file=>[file,hash("output/"+file)]));
write("output/web-build.json",JSON.stringify({schema:"fairyc.brownie-web/v1",review:hash("review.json"),
    locations:JSON.parse(text("locations.json")),adapter:hash(process.argv[2]),version,engine:review.engineSHA256,lock:review.engine["fairy.lock"],sdk:profile.compiledSDK,
    clock:review.clock,memoryBytes,stackBytes,inputBytes,compile,movement,scalar,sha256},null,2)+"\n");
