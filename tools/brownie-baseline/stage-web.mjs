// Stage the original mixed control by default. Paired builds supply a fresh native receipt.
import {readFileSync,writeFileSync,copyFileSync,readdirSync,mkdirSync} from "node:fs";
import {join} from "node:path";
import {createHash} from "node:crypto";
import assert from "node:assert/strict";

import {resolve} from "node:path";
import {fileURLToPath} from "node:url";
export function stageWeb(control,build,dest,receipt,normalized) {
    const json=(dir,name)=>JSON.parse(readFileSync(join(dir,name)));
    const hash=(dir,name)=>createHash("sha256").update(readFileSync(join(dir,name))).digest("hex");
    const old=json(control,"build.json"), web=json(build,"web-build.json");
    assert.equal(old.brownie,"3.70.0");
    assert.equal(web.schema,"fairyc.brownie-web/v1");
    if(!receipt) assert.equal(old.engineSHA256,web.engine);
    const profile=json(build,"engine-profile.json");
    assert.equal(profile.compiledSDK,web.sdk);
    mkdirSync(dest);
    const sha256={};
    function stage(dir,name,expected) {
        assert.equal(hash(dir,name),expected,name);
        copyFileSync(join(dir,name),join(dest,name));
        sha256[name]=expected;
    }
    for(const name of ["fairyc.wasm","scalar.wasm","fairyc.mjs","scalar.mjs","libbrownie_move.a","engine-profile.json"])
        assert.ok(Object.hasOwn(web.sha256,name),name);
    for(const name of readdirSync(control)) {
        if(name==="build.json" || Object.hasOwn(web.sha256,name)) continue;
        assert.ok(!/\.(wasm|a)$/.test(name),name);
        stage(control,name,old.sha256[name]);
    }
    for(const [name,sum] of Object.entries(web.sha256)) {
        assert.match(name,/^[a-zA-Z0-9_-]+\.[a-z0-9]+$/);
        if(!receipt) assert.equal(sum,old.sha256[name],"web baseline drift: "+name);
        stage(build,name,sum);
    }
    stage(build,"web-build.json",hash(build,"web-build.json"));
    // Brownie verification binds fairyRevision to the native receipt.
    const {brownie}=old;
    const versionIndependentSHA256=receipt?normalized:old.versionIndependentSHA256;
    const fairyRevision=receipt?receipt.compilerRevision:old.fairyRevision;
    const nativeSHA256=receipt?receipt.librarySha256:old.nativeSHA256;
    const {language,sdk,emcc,target,compileFlags,compiledSDK}=profile;
    const {memoryBytes,stackBytes,scalar}=web;
    writeFileSync(join(dest,"build.json"),JSON.stringify({
        verificationOnly:true,fairyRevision,nativeSHA256,brownie,versionIndependentSHA256,
        webAdapterSHA256:web.adapter,review:web.review,engineSHA256:web.engine,engineVersion:profile.version,
        language,sdk,emcc,target,compileFlags,compiledSDK,memoryBytes,stackBytes,
        ...web.movement,mode:"archive",compile:web.compile.slice(0,3),scalar,sha256
    },null,2)+"\n");
}
if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
    assert.equal(process.argv.length,5);
    stageWeb(...process.argv.slice(2));
}
