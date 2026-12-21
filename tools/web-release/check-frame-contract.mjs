// Exercise both profiles using the documented queries, with no writes to the checkout.
import assert from "node:assert/strict";
import {execFileSync, spawnSync} from "node:child_process";
import {copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from "node:fs";
import {tmpdir} from "node:os";
import {join, resolve} from "node:path";
import {pathToFileURL} from "node:url";
import {createRequire} from "node:module";

const Ajv = createRequire(import.meta.url)("ajv/dist/2020");
const ajv = new Ajv({strict:false});
const read = file => JSON.parse(readFileSync(file, "utf8"));
for (const name of ["browser-diagnostic-v1","browser-plan-v1","browser-plan-v2","frame-capabilities-v1","browser-plan-v3",
    "browser-bindings-v1","browser-bindings-v2","browser-frames-v1","browser-frames-v2"]) {
    ajv.addSchema(read("spec/cli/" + name + ".schema.json"));
}
function validate(record) {
    assert(ajv.validate("urn:" + record.schema.replace(".",":").replace("/",":"),record),
        ajv.errorsText());
}
const source = resolve("examples/sprite_batch_v2");
const docs = readFileSync(join(source,"README.md"),"utf8").split("## Frame input discovery\n")[1];
const commands = docs.match(/```sh\n([^`]+)```/)[1].trim().split("\n");
const work = mkdtempSync(join(tmpdir(),"fairyc-contract-"));
try {
    const fc = join(work,"fairyc");
    execFileSync("go",["build","-mod=readonly","-o",fc,"./cmd/fairyc"]);
    const run = (...args) => execFileSync(fc,args,{cwd:work, encoding:"utf8"});
    const query = command => {
        const [bin,...args] = command.split(/\s+/);
        assert.equal(bin,"fairyc");
        const record = JSON.parse(run(...args));
        validate(record);
        return record;
    };
    const caps = query(commands[0]);
    mkdirSync(join(work,"src"));
    for (const file of ["fairy.toml","src/main.fy","consumer.mts"])
        copyFileSync(join(source,file),join(work,file));
    const automation = docs.split("## Automated browser builds\n")[1];
    const steps = automation.match(/```sh\n([^`]+)```/)[1].trim().split("\n")
        .map(line => line.split(/\s+/));
    const [check, plan, link, extract, ...checks] = steps;
    const product = run("--version").match(/^product: v?(\d+)\.(\d+)\./m);
    assert(product && (+product[1] > 3 || (+product[1] === 3 && +product[2] >= 39)));
    assert.deepEqual(check,["fairyc","check","--target",caps.target]);
    assert.equal(plan[0],"fairyc");
    assert.equal(link[0],"fairyc");
    const probe = (args, status, code) => {
        const result = spawnSync(fc,args.slice(1),{cwd:work,encoding:"utf8",env:{...process.env,PATH:""}});
        assert.equal(result.status,status,result.stderr);
        assert.equal(status ? result.stdout : result.stderr,"");
        const report = JSON.parse(status ? result.stderr : result.stdout);
        validate(report);
        if (status) {
            assert.equal(report.exitCode,status);
            assert.equal(report.code,code);
        }
        return report;
    };
    run(...check.slice(1));
    const wrong = plan.map(arg => arg.replace("=fairy_step","=fairy_wrong"));
    const empty = probe(plan.map(arg => arg.startsWith("main::") ? "" : arg),2,"EXPORT_FORMAT");
    assert.equal(empty.actual,"");
    const error = probe(wrong,6,"FRAME_EXPORT");
    const corrected = wrong.map(arg => arg.replace("="+error.actual,"="+error.expected));
    assert.deepEqual(corrected,plan);
    const planned = probe(corrected,0);
    probe([...plan,"--frame-buffer"],2,"PROFILE_CONFLICT");
    const main = join(work,"src/main.fy");
    const original = readFileSync(main);
    try {
        writeFileSync(main,original.toString().replaceAll("i32","i64"));
        const mismatch = probe(plan,6,"FRAME_SIGNATURE");
        assert.equal(mismatch.actual,"(i64, i64) -> i64");
        assert.equal(mismatch.expected,"(i32, i32) -> i32");
    } finally {
        writeFileSync(main,original);
    }
    run(...link.slice(1));
    assert.deepEqual(extract,["unzip","build/auto.zip","-d","build/auto"]);
    execFileSync("unzip",extract.slice(1),{cwd:work});
    assert.deepEqual(read(join(work,"build/auto/build.json")).arguments,planned.build.arguments);
    assert.deepEqual(checks,[["node","verify-bindings.mjs","build/auto"],["node","verify.mjs","build/auto"]]);
    for (const [,script,dir] of checks)
        execFileSync(process.execPath,[join(source,script),join(work,dir)],{stdio:"inherit"});
    const fixture = read(join(source,"fixture.json"));
    for (const [name,c] of Object.entries(caps.profiles)) {
        const command = commands[1].replace("--frame-buffer-v2",c.flag);
        const {build,frameContract} = query(command);
        assert.equal(build.profile,name);
        assert.deepEqual(frameContract,c);
        validate(build);
        const wrong = name==="frames"?"frames-v2":"frames";
        assert.equal(ajv.validate("urn:fairyc:browser-plan:v3",
            {schema:"fairyc.browser-plan/v3",build,frameContract:caps.profiles[wrong]}),false);
        const args = command.split(/\s+/).slice(1).filter(s=>s!=="--plan" && s!=="--frame-contract");
        const dir = join(work,"build",name==="frames-v2"?"bound":"legacy");
        run(...args,"--output","build/"+name+".zip");
        execFileSync("unzip",["-q",join(work,"build",name+".zip"),"-d",dir]);
        const manifest = read(join(dir,"build.json"));
        const bindings = read(join(dir,"bindings.json"));
        validate(manifest);
        validate(bindings);
        assert.equal(bindings.profile,name);
        assert.deepEqual(manifest.exports,build.exports);
        assert.deepEqual(manifest.arguments,build.arguments);
        const {loadChecked} = await import(pathToFileURL(join(dir,"fairyc.mjs")));
        const wasm = readFileSync(join(dir,"fairyc.wasm"));
        const session = await loadChecked("data:application/wasm;base64,"+wasm.toString("base64"));
        assert.equal(session.capacity,c.maxRecords);
        assert.equal(session.version,c.version);
        const count = fixture.initial.length;
        const records = new Int32Array(count*c.recordBytes/4);
        for (const [i,row] of fixture.initial.entries())
            for (const [j,field] of c.fields.entries()) records[(i*c.recordBytes+field.offset)/4] = row[j];
        session.init(records);
        const declarations = readFileSync(join(dir,"fairyc.d.mts"),"utf8");
        for (const u of c.updates) {
            assert(declarations.includes("  "+u.method+"("));
            const data = new Int32Array((u.fixedBytes+u.bytesPerRecord*count)/4);
            if (u.mode==="absolute") session.applyPositions(new Int32Array(count*2));
            const rows = u.mode==="absolute"?fixture.expected:fixture.delta;
            for (let i=0;i<(u.bytesPerRecord?count:1);i++)
                for (const [j,f] of u.fields.entries()) data[(i*u.bytesPerRecord+f.offset)/4] = rows[i][j];
            const frame = session[u.method](u.transport==="scalar"?data[0]:data);
            const output = frame.copyTo(new Int32Array(records.length));
            assert.deepEqual([...output],name==="frames"?[7,20,8,8,27,10,6,6]:fixture.expected.flat());
        }
        session.shutdown();
        console.log(name,"contract and checked module passed");
    }
    execFileSync("tsc",["--strict","--noEmit","--target","es2022","--module","nodenext","consumer.mts"],
        {cwd:work,stdio:"inherit"});
} finally {
    rmSync(work,{recursive:true,force:true});
}
