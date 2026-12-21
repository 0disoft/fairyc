// Run with the pinned Emscripten toolchain on PATH.
import {test} from "node:test";
import {throws} from "node:assert/strict";
import {execFileSync} from "node:child_process";
import {mkdtempSync, rmSync, writeFileSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {verifyArchive} from "../archive.mjs";

test("archive admission checks the object list and definitions separately", t => {
    const cwd = mkdtempSync(join(tmpdir(),"fairyc-archive-"));
    t.after(()=>rmSync(cwd,{recursive:true,force:true}));
    const compile = (name,body) => {
        writeFileSync(join(cwd,name+".c"),body);
        execFileSync("emcc",["-c",name+".c","-o",name+".o"],{cwd});
        execFileSync("emar",["rcsD","test.a",name+".o"],{cwd});
    };
    const profile = {exports:["fairy_tick"],privateDefinitions:[],emission:{cImports:[]}};
    const inspect = ()=>verifyArchive(join(cwd,"test.a"),["host.o"],profile);
    const tick = "int fairy_tick(void) { return 0; }";
    compile("host",tick);
    inspect();
    compile("host",tick+"\nint unexpected(void) { return 1; }");
    throws(inspect,/archive definitions differ/);
    compile("host",tick);
    compile("extra","int extra(void) { return 2; }");
    throws(inspect,/unexpected archive members/);
});
