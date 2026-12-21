// Run from a clean candidate checkout. Only the JSON report leaves staging.
import assert from "node:assert/strict";
import {execFileSync} from "node:child_process";
import {createHash} from "node:crypto";
import {copyFileSync,mkdirSync,mkdtempSync,readFileSync,rmSync,writeFileSync} from "node:fs";
import {tmpdir} from "node:os";
import {dirname,join,resolve} from "node:path";
import {pathToFileURL} from "node:url";
import {browserCheck,playwrightVersion} from "./web-release/browser.mjs";
import {createReport,engineSHA256,passed,profiles,sdkInputs,skipped,target,validate,validateResult,verified} from "./web-release/evidence.mjs";

const root=process.cwd();
const hash=path=>createHash("sha256").update(readFileSync(path)).digest("hex");
const run=(cmd,args,cwd=root,env=process.env)=>execFileSync(cmd,args,
    {cwd,env,encoding:"utf8",timeout:600000,stdio:"pipe"}).trim();
const read=path=>JSON.parse(readFileSync(path,"utf8"));
const load=path=>import(pathToFileURL(path).href);
const example=join(root,"examples/brownie_engine");
const projection=join(root,"examples/webgpu_projection");

function checkSource(revision) {
    assert.match(revision,/^[0-9a-f]{40}$/);
    assert.equal(run("git",["rev-parse","HEAD"]),revision,"wrong candidate");
    assert.equal(run("git",["status","--porcelain","--untracked-files=all"]),"","dirty candidate");
}

function build(name,site,compiler) {
    const extra=[];
    if (name==="brownie") {
        const engine=resolve(process.env.BROWNIE_ENGINE);
        run("go",["run","./tools/dev/fairyc-brownie",engine,site]);
        assert.equal(readFileSync(join(site,"engine.sha256"),"utf8").trim(),engineSHA256);
        for (const file of ["host.c","session.mjs","build.mjs","archive.mjs","client.mjs","movement.mjs",
            "worker.mjs","verify.mjs","verify-movement.mjs","verify-batch.mjs","verify-worker.mjs","test.mjs"]) {
            copyFileSync(join(example,file),join(site,file));
            extra.push(file);
        }
        copyFileSync("internal/cstdlib/stage0_text_view.c",join(site,"stage0_text_view.c"));
        copyFileSync("internal/cdriver/browser_loader.mjs",join(site,"inspect.mjs"));
        run(process.execPath,["build.mjs","source"],site);
    } else {
        const scalar=name==="scalar";
        const source=scalar?join(root,"examples/browser_scalar"):projection;
        mkdirSync(join(site,"src"));
        for (const file of ["fairy.toml","src/main.fy"]) {
            copyFileSync(join(source,file),join(site,file));
            extra.push(file);
        }
        const exports=scalar?["version=fairy_version","add=fairy_add"]:
            ["sine=fairy_sin","cosine=fairy_cos","distance=fairy_distance","bearing=fairy_bearing","screen_x=fairy_x","screen_y=fairy_y"];
        run(compiler,["experimental","build-lib","--target",target,"--cc","emcc","--release",
            scalar?"--bindings":"--f32-bits",...exports.flatMap(item=>["--export","main::"+item]),
            "--output","build/web.zip"],site);
        run("unzip",["-oq","build/web.zip"],site);
        if (scalar) {
            extra.push("bindings.json","fairyc.d.ts","fairyc.d.mts");
        } else {
            for (const file of ["verify.mjs","renderer.mjs","sprite.wgsl"]) {
                copyFileSync(join(file==="verify.mjs"?projection:"examples/webgpu_move_x",file),join(site,file));
                extra.push(file);
            }
        }
    }
    const record=read(join(site,"build.json"));
    assert.equal(record.target,target);
    assert.deepEqual(record.imports,[]);
    const {sha256,emcc,memoryBytes,stackBytes,engineVersion,engineSHA256:engine,compiledSDK}=record;
    for (const [file,digest] of Object.entries(sha256)) assert.equal(hash(join(site,file)),digest);
    for (const file of [...extra,"build.json"]) sha256[file]=hash(join(site,file));
    return passed({sha256,emcc,memoryBytes,stackBytes,args:record.args??record.arguments,
        ...(name==="brownie"?{engineVersion,engineSHA256:engine,compiledSDK,language:record.language,sdk:record.sdk,mode:record.mode}:{})});
}

async function nodeCheck(name,site) {
    const bytes=readFileSync(join(site,"fairyc.wasm"));
    if (name==="projection") {
        const {positions}=await (await load(join(site,"verify.mjs"))).project(bytes);
        return passed({final:Array.from(positions.slice(-4))});
    }
    const url="data:application/wasm;base64,"+bytes.toString("base64");
    if (name==="scalar") {
        const api=await (await load(join(site,"fairyc.mjs"))).loadChecked(url);
        assert.equal(api.fairy_version(),1);
        return passed({add:api.fairy_add(10,-3)});
    }
    run(process.execPath,["test.mjs"],site);
    const [move,trap]=await (await load(join(site,"verify.mjs"))).verify(url);
    return passed({move:[move.x,move.fuel_used],trap:[trap.x,trap.error,trap.offset,trap.fuel_used]});
}

function compare(site) {
    if (!process.env.BROWNIE_SDK) return skipped("native-sdk-unavailable");
    const sdk=join(site,"native");
    for (const [path,digest] of Object.entries(sdkInputs)) {
        const file=join(sdk,path);
        mkdirSync(dirname(file),{recursive:true});
        copyFileSync(join(process.env.BROWNIE_SDK,path),file);
        assert.equal(hash(file),digest);
    }
    const env={...process.env,CC:"cc",BC5_CELL_CODEC:join(site,"abi5_runtime.c")};
    run("sh",[join(example,"compare.sh"),sdk,site],root,env);
    return passed({cc:run("cc",["--version"]).split("\n")[0],inputs:sdkInputs,events:2,cells:8});
}

async function record(revision,directory) {
    const compiler=join(directory,"fairyc");
    run("go",["build","-o",compiler,"./cmd/fairyc"]);
    const report=createReport(revision,{go:run("go",["version"]),node:process.version,
        playwright:playwrightVersion(),compilerSHA256:hash(compiler),
        chromiumChannel:process.env.WEB_CHROME==="1"?"chrome":"chromium",vulkan:process.env.WEB_VULKAN==="1"});
    for (const [name,gates] of Object.entries(profiles)) {
        const profile=report.profiles[name], site=join(directory,name);
        mkdirSync(site);
        for (const key of gates) {
            if (name==="brownie" && !process.env.BROWNIE_ENGINE) {
                profile.checks[key]=skipped("reviewed-engine-unavailable");
                continue;
            }
            if (key!=="build" && profile.checks.build.status!=="passed") continue;
            try {
                switch (key) {
                case "build": profile.checks[key]=build(name,site,compiler); break;
                case "node": profile.checks[key]=await nodeCheck(name,site); break;
                case "nativeComparison": profile.checks[key]=compare(site); break;
                default: profile.checks[key]=await browserCheck(site,name,key==="firefoxWorker"?"firefox":"chromium");
                }
                const outcome=profile.checks[key];
                if (outcome.status==="passed") validateResult(name,key,outcome.result);
            } catch (error) {
                console.error(name,key,error.message);
                profile.checks[key]={status:"failed",reason:"check-failed"};
            }
            console.log(name,key,profile.checks[key].status);
        }
        profile.verified=verified(name,profile.checks);
    }
    return report;
}

const [mode,revision,file,...extra]=process.argv.slice(2);
assert.ok(["run","verify"].includes(mode) && file && (!extra.length || mode==="verify" && extra.length===2),
    "usage: node tools/release-web-record.mjs run|verify SHA REPORT.json [NATIVE.json ARCHIVE_DIR]");
if (mode==="run") {
    checkSource(revision);
    const directory=mkdtempSync(join(tmpdir(),"fairyc-web-release-"));
    try {
        const result=await record(revision,directory);
        checkSource(revision);
        validate(result,revision);
        writeFileSync(file,JSON.stringify(result,null,2)+"\n",{flag:"wx"});
    } finally { rmSync(directory,{recursive:true,force:true}); }
}
const report=read(file);
validate(report,revision);
if (extra.length) {
    const native=read(extra[0]);
    assert.equal(native.revision,revision,"native and web revisions differ");
    const {verifyCandidateArchives}=await import("./release-candidate-record.mjs");
    await verifyCandidateArchives(native,extra[1]);
    console.log("native archives verified",revision);
}
for (const [name,profile] of Object.entries(report.profiles)) {
    console.log(name,profile.verified?"verified":"unverified");
    if (Object.values(profile.checks).some(check=>check.status==="failed")) process.exitCode=1;
}
