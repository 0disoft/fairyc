// Run from the repository root with the Go CLI, emcc, unzip and tsc available.
import assert from "node:assert/strict";
import {execFileSync,spawnSync} from "node:child_process";
import {appendFileSync,cpSync,mkdtempSync,readFileSync,rmSync,writeFileSync} from "node:fs";
import {tmpdir} from "node:os";
import {join,resolve} from "node:path";
import {pathToFileURL} from "node:url";

const compiler = resolve(process.argv[2]);
const root = mkdtempSync(join(tmpdir(),"fairyc-bindings-"));
const url = bytes => "data:application/wasm;base64,"+bytes.toString("base64");
try {
    for (const [dir,flag,name] of [
        ["browser_scalar","","add"], ["browser_frames","--frame-buffer","step"],
        ["brownie_cells","--abi5-cells","add_bits"], ["brownie_runtime","--abi5-runtime","width"],
        ["f32_storage","--f32-bits","sample"]
    ]) {
        const cwd = join(root,dir);
        cpSync(join("examples",dir,"src"),join(cwd,"src"),{recursive:true});
        cpSync(join("examples",dir,"fairy.toml"),join(cwd,"fairy.toml"));
        const args = ["experimental","build-lib","--target","wasm32-unknown-emscripten",
            "--cc","emcc","--bindings","--export","main::"+name+"=fairy_"+name];
        if (flag) args.push(flag);
        if (!flag) for (const type of ["u8","i8","u16","i16","u32","u64","i64"]) {
            appendFileSync(join(cwd,"src/main.fy"),"\nexport echo_"+type+"(x: "+type+") -> "+type+" { return x }\n");
            args.push("--export","main::echo_"+type+"=fairy_"+type);
        }
        const plan = JSON.parse(execFileSync(compiler,[...args,"--plan"],{cwd}));
        execFileSync(compiler,[...args,"--output","build/api.zip"],{cwd});
        assert.deepEqual(execFileSync("unzip",["-Z1","build/api.zip"],{cwd,encoding:"utf8"}).trim().split("\n"),plan.files);
        execFileSync("unzip",["-q","build/api.zip","-d","site"],{cwd});
        const site = join(cwd,"site"), trusted = join(cwd,"trusted.json");
        cpSync(join(site,"bindings.json"),trusted);
        const contract = JSON.parse(readFileSync(trusted));
        assert.deepEqual(contract.functions.map(f=>f.symbol),plan.exports);
        execFileSync(process.execPath,["tools/verify-browser.mjs",trusted,site]);
        const m = await import(pathToFileURL(join(site,"fairyc.mjs")));
        const bytes = readFileSync(join(site,"fairyc.wasm"));
        const api = await m.loadChecked(url(bytes));
        switch (plan.profile) {
        case "scalar": {
            assert.equal(api.fairy_add(-3,10),7);
            assert.throws(()=>api.fairy_add(1),TypeError);
            assert.throws(()=>api.fairy_add(1,2,3),TypeError);
            assert.throws(()=>api.fairy_add(0.5,1),TypeError);
            assert.throws(()=>api.fairy_add(2**31,0),RangeError);
            for (const [kind,lo,hi] of [["u8",0,255],["i8",-128,127],["u16",0,65535],
                ["i16",-32768,32767],["u32",0,0xffffffff],["i64",-(1n<<63n),(1n<<63n)-1n],
                ["u64",0n,(1n<<64n)-1n]]) {
                const f = api["fairy_"+kind], one = typeof hi==="bigint"?1n:1;
                assert.equal(f(lo),lo);
                assert.equal(f(hi),hi);
                assert.throws(()=>f(lo-one),RangeError);
                assert.throws(()=>f(hi+one),RangeError);
                assert.throws(()=>f(one===1?1n:1),TypeError);
            }
            // Swap two equal-length export names. Both modules are valid and
            // have the same name set, but the function indices no longer match.
            const swapped = Buffer.from(bytes);
            const a = swapped.indexOf("fairy_i64"), b = swapped.indexOf("fairy_i16");
            assert.ok(a>=0 && b>=0);
            swapped.write("fairy_i16",a);
            swapped.write("fairy_i64",b);
            await m.inspect(swapped);
            await assert.rejects(m.loadChecked(url(swapped)),/signature mismatch/);
            const changed = Buffer.concat([bytes,Buffer.from([0,2,1,65])]);
            await assert.rejects(m.loadChecked(url(changed)),/digest mismatch/);
            appendFileSync(join(site,"fairyc.mjs"),"\n");
            assert.throws(()=>execFileSync(process.execPath,["tools/verify-browser.mjs",trusted,site],{stdio:"pipe"}),
                e=>e.stderr.toString().includes("digest mismatch: fairyc.mjs"));
            break;
        }
        case "f32-bits":
            assert.equal(contract.functions[0].result,"f32-bits");
            for (const bits of [0x80000000,0x7fc01234,0xffc01234]) assert.equal(api.fairy_sample(1,bits),bits);
            assert.throws(()=>api.fairy_sample(1,NaN),TypeError);
            break;
        case "frames": {
            const frame = api.init(new Int32Array([10,0,0,0]));
            const next = api.tick(-3,frame);
            assert.equal(next.copyTo(new Int32Array(4))[0],7);
            assert.equal(api.tick(-3,frame),false);
            assert.throws(()=>frame.copyTo(new Int32Array(4)),/stale/);
            api.shutdown();
            break;
        }
        case "cells":
            assert.equal(api.fairy_add_bits(-(1n<<63n),0n),-(1n<<63n));
            assert.throws(()=>api.fairy_add_bits(1,0n),TypeError);
            break;
        case "runtime":
            assert.equal(api.fairy_width(),1);
            break;
        default: throw Error("unrecognized profile");
        }
        console.log("PASS",plan.profile);
    }
    const args = ["--noEmit","--strict","--target","es2022","--module","nodenext","probe.mts"];
    writeFileSync(join(root,"probe.mts"),`
import {loadChecked} from "./browser_scalar/site/fairyc.mjs";
import {loadChecked as frames} from "./browser_frames/site/fairyc.mjs";
import {Cell} from "./brownie_cells/site/fairyc.mjs";
import {loadChecked as runtime} from "./brownie_runtime/site/fairyc.mjs";
import {loadChecked as math, type F32Bits} from "./f32_storage/site/fairyc.mjs";
const api = await loadChecked();
const x: bigint = api.fairy_i64(new Cell(1n).i64);
const bits: F32Bits = (await math()).fairy_sample(1,0x80000000);
const width: number = (await runtime()).fairy_width();
const next = (await frames()).tick(1);
if (next) next.copyTo(new Int32Array(4));
`);
    execFileSync("tsc",args,{cwd:root,stdio:"inherit"});
    appendFileSync(join(root,"probe.mts"),"api.fairy_i64(1);\n");
    const rejected = spawnSync("tsc",args,{cwd:root,encoding:"utf8"});
    assert.ok(rejected.status!==0 && rejected.stdout.includes("TS2345"),rejected.stdout);
    console.log("PASS TypeScript");
} finally { rmSync(root,{recursive:true,force:true}); }
