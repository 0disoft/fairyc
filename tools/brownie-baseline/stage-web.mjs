// Verification only. Keep Brownie's native control identity separate from
// the newly installed web adapter. Never publish this mixed-version set.
import {readFileSync,writeFileSync,copyFileSync,readdirSync,mkdirSync} from "node:fs";
import {join} from "node:path";
import {createHash} from "node:crypto";
import assert from "node:assert/strict";

const [control,build,dest]=process.argv.slice(2);
const json=(dir,name)=>JSON.parse(readFileSync(join(dir,name)));
const hash=(dir,name)=>createHash("sha256").update(readFileSync(join(dir,name))).digest("hex");
const old=json(control,"build.json"), web=json(build,"web-build.json");
assert.equal(old.brownie,"3.70.0");
assert.equal(web.schema,"fairyc.brownie-web/v1");
assert.equal(old.engineSHA256,web.engine);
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
    assert.equal(sum,old.sha256[name],"web baseline drift: "+name);
    stage(build,name,sum);
}
stage(build,"web-build.json",hash(build,"web-build.json"));
// Brownie verification binds fairyRevision to the native receipt.
const {fairyRevision,nativeSHA256,brownie,versionIndependentSHA256}=old;
const {language,sdk,emcc,target,compileFlags,compiledSDK}=profile;
const {memoryBytes,stackBytes,scalar}=web;
writeFileSync(join(dest,"build.json"),JSON.stringify({
    verificationOnly:true,fairyRevision,nativeSHA256,brownie,versionIndependentSHA256,
    webAdapterSHA256:web.adapter,review:web.review,engineSHA256:web.engine,engineVersion:profile.version,
    language,sdk,emcc,target,compileFlags,compiledSDK,memoryBytes,stackBytes,
    ...web.movement,mode:"archive",compile:web.compile.slice(0,3),scalar,sha256
},null,2)+"\n");
