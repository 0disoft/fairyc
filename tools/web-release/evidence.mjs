import assert from "node:assert/strict";

export const profiles = {
    scalar: ["build","node","chromiumWorker","firefoxWorker"],
    brownie: ["build","node","nativeComparison","chromiumWorker","firefoxWorker"],
    projection: ["build","node","hardwarePixels"],
};
export const target = "wasm32-unknown-emscripten";
export const sdkInputs = {
    "lib/libbrownie.so.5":"fb2550c3db4ff35827561e8082dad4d11b9b429fe982fa34174a18d9800f1581",
    "include/brownie_v5.h":"c735d21150b3b845690fb4150fa6f8144119d8131609685e36d3911e6f9bd77a",
    "examples/move_x_v1.h":"5f89a10a5617051415f5d8c6d49d1d81b711869b0df599bdbb163c17bb8503df",
    "examples/move_x_v1.c":"f9ddd94a7af6bed16df1dad752e2c33f1386a91b3d38b9fb91716bab80052987",
    "examples/move_x_v1.brc":"6c79ecd8b47af5966f78982c05b70f9f79594c4ec28003097d6c26758f8bcd2f",
};
export const engineSHA256 = "8cccdf55bd562df7d41eabcc0d9bd8b06e8986cdb30af1c13c1e550fec1b5ed1";
export const skipped = reason => ({status:"not-run",reason});
export const passed = result => ({status:"passed",result});

export function createReport(revision,tools) {
    return {schema:"fairyc.web-candidate/v1",revision,target,experimental:true,tools,
        profiles:Object.fromEntries(Object.entries(profiles).map(([name,gates])=>[name,{
            verified:false,checks:Object.fromEntries(gates.map(key=>[key,skipped("build-unavailable")]))
        }]))};
}

export function verified(name,checks) {
    return profiles[name].every(key=>checks[key]?.status==="passed");
}

export function hardware(info) {
    return info?.isFallbackAdapter===false && !!info.vendor &&
        !/swiftshader|llvmpipe|lavapipe|software|basic render/i.test(
            [info.vendor,info.architecture,info.device,info.description].join(" "));
}

export function validateResult(name,key,result) {
    assert.ok(result && typeof result==="object");
    if (key==="build") {
        assert.equal(result.emcc,"3.1.69");
        assert.equal(result.memoryBytes,16<<20);
        assert.equal(result.stackBytes,(name==="brownie"?4:1)<<20);
        assert.ok(Array.isArray(result.args) && result.args.includes("fairyc.wasm"));
        assert.ok(result.args.includes("-sINITIAL_MEMORY="+result.memoryBytes));
        assert.ok(result.args.includes("-sSTACK_SIZE="+result.stackBytes));
        const required = name==="brownie" ?
            ["host.c","engine.c","abi5_runtime.c","stage0_text_view.c","engine-profile.json","client.mjs","worker.mjs","movement.mjs"] :
            ["exports.c","fairyc_exports.h"];
        for (const file of [...required,"fairyc.mjs","fairyc.wasm","build.json"])
            assert.match(result.sha256[file],/^[a-f0-9]{64}$/);
        if (name==="brownie") {
            assert.equal(result.engineSHA256,engineSHA256);
            assert.equal(result.engineVersion,"3.30.0");
            assert.equal(result.mode,"source");
            assert.equal(result.language,21);
            assert.equal(result.sdk,"2.0.0");
            assert.match(result.compiledSDK,/^fypi1-sha256-[a-f0-9]{64}$/);
        }
        return;
    }
    if (key==="nativeComparison") {
        assert.deepEqual(result.inputs,sdkInputs);
        assert.equal(result.events,2);
        assert.equal(result.cells,8);
        assert.ok(result.cc);
        return;
    }
    if (key==="hardwarePixels") {
        assert.ok(hardware(result.adapter));
        assert.equal(result.pixelsChecked,4096);
        assert.equal(result.draws,1000);
        assert.ok(result.version);
        return;
    }
    if (key.endsWith("Worker")) assert.ok(result.version);
    if (name==="brownie") {
        assert.deepEqual(result.move,[7,5]);
        assert.deepEqual(result.trap,[2147483647,6,49,4]);
        if (key.endsWith("Worker")) assert.equal(result.recovery,"passed");
    } else if (name==="scalar") assert.equal(result.add,7);
    else assert.deepEqual(result.final,[20,39,8,8]);
}

export function validate(report,revision) {
    assert.match(revision,/^[a-f0-9]{40}$/);
    assert.equal(report.revision,revision);
    assert.equal(report.schema,"fairyc.web-candidate/v1");
    assert.equal(report.target,target);
    assert.equal(report.experimental,true);
    assert.ok(report.tools.node && report.tools.go);
    assert.match(report.tools.compilerSHA256,/^[0-9a-f]{64}$/);
    assert.deepEqual(Object.keys(report.profiles).sort(),Object.keys(profiles).sort());
    for (const [name,gates] of Object.entries(profiles)) {
        const {checks,verified:claim}=report.profiles[name];
        assert.deepEqual(Object.keys(checks).sort(),[...gates].sort());
        for (const key of gates) {
            const check=checks[key];
            if (check.status==="passed") {
                assert.equal(checks.build.status,"passed");
                if (key.endsWith("Worker") || key==="hardwarePixels") assert.ok(report.tools.playwright);
                validateResult(name,key,check.result);
            } else {
                assert.ok(["failed","not-run"].includes(check.status));
                assert.match(check.reason,/^[a-z0-9-]+$/);
            }
        }
        assert.equal(claim,verified(name,checks),name+" verification mismatch");
    }
}
