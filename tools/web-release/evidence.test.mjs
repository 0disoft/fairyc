import {execFileSync} from "node:child_process";
import {mkdtempSync,rmSync,writeFileSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {fileURLToPath} from "node:url";
import {test} from "node:test";
import assert from "node:assert/strict";
import {createReport,engineSHA256,hardware,passed,profiles,sdkInputs,skipped,validate,verified} from "./evidence.mjs";

const revision="1".repeat(40);
const digest="b".repeat(64);
function fixture() {
    const report=createReport(revision,{node:"26",go:"1.27",playwright:"1.62.1",compilerSHA256:digest});
    const brownie=report.profiles.brownie;
    const sha256=Object.fromEntries(["host.c","engine.c","abi5_runtime.c","stage0_text_view.c","engine-profile.json",
        "client.mjs","worker.mjs","movement.mjs","fairyc.wasm","fairyc.mjs","build.json"].map(name=>[name,digest]));
    const events={move:[7,5],trap:[2147483647,6,49,4]};
    brownie.checks={
        build:passed({sha256,emcc:"3.1.69",memoryBytes:16777216,stackBytes:4194304,
            args:["-sINITIAL_MEMORY=16777216","-sSTACK_SIZE=4194304","fairyc.wasm"],
            engineSHA256,engineVersion:"3.30.0",compiledSDK:"fypi1-sha256-"+digest,language:21,sdk:"2.0.0",mode:"source"}),
        nativeComparison:passed({inputs:{...sdkInputs},events:2,cells:8,cc:"gcc"}),
        node:passed(events),
        chromiumWorker:passed({...events,version:"159",recovery:"passed"}),
        firefoxWorker:passed({...events,version:"153",recovery:"passed"}),
    };
    brownie.verified=true;
    return report;
}

test("web checks are bound to the exact revision and profile",()=>{
    const report=fixture();
    validate(report,revision);
    assert.throws(()=>validate(report,"2".repeat(40)));
    report.profiles.scalar.verified=true;
    assert.throws(()=>validate(report,revision));
});

test("no missing or skipped required gate can verify Brownie",()=>{
    for (const gate of profiles.brownie) {
        const report=fixture(), checks=report.profiles.brownie.checks;
        delete checks[gate];
        assert.throws(()=>validate(report,revision));
        checks[gate]=skipped("input-unavailable");
        assert.equal(verified("brownie",checks),false);
        assert.throws(()=>validate(report,revision));
    }
    const report=fixture();
    report.profiles.brownie.checks.nativeComparison=skipped("native-sdk-unavailable");
    report.profiles.brownie.verified=false;
    validate(report,revision);
});

test("reject incomplete input identities, altered settings and event mismatches",()=>{
    for (const change of [
        c=>delete c.build.result.sha256["worker.mjs"],
        c=>c.build.result.stackBytes=1048576,
        c=>c.build.result.engineSHA256=digest,
        c=>c.nativeComparison.result.inputs["lib/libbrownie.so.5"]=digest,
        c=>c.firefoxWorker.result.trap[2]++,
        c=>delete c.chromiumWorker.result.recovery,
        c=>c.nativeComparison.result.cells=7,
    ]) {
        const report=fixture();
        change(report.profiles.brownie.checks);
        assert.throws(()=>validate(report,revision));
    }
});

test("unavailable, software and fallback adapters never establish hardware evidence",()=>{
    for (const info of [null,{}, {vendor:"intel",isFallbackAdapter:true},
        {vendor:"google",description:"SwiftShader",isFallbackAdapter:false}])
        assert.equal(hardware(info),false);
    assert.equal(hardware({vendor:"intel",isFallbackAdapter:false}),true);
});

test("CLI keeps native and web verdicts separate and rejects a cross-revision join",t=>{
    const tmp=mkdtempSync(join(tmpdir(),"fairyc-web-test-"));
    t.after(()=>rmSync(tmp,{recursive:true,force:true}));
    const web=join(tmp,"web.json"),native=join(tmp,"native.json");
    const tool=fileURLToPath(new URL("../release-web-record.mjs",import.meta.url));
    const run=(...args)=>execFileSync(process.execPath,[tool,"verify",revision,web,...args],
        {encoding:"utf8",stdio:"pipe"});
    writeFileSync(web,JSON.stringify(fixture()));
    assert.match(run(),/scalar unverified\nbrownie verified\nprojection unverified/);
    writeFileSync(native,JSON.stringify({revision:"2".repeat(40)}));
    assert.throws(()=>run(native,tmp),/native and web revisions differ/);
});
