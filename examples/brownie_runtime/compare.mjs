// Optional Linux differential check against a local Brownie C checkout.
import {execFileSync} from "node:child_process";
import {mkdtempSync, readFileSync, rmSync} from "node:fs";
import {tmpdir} from "node:os";
import {join, resolve} from "node:path";
import {load} from "./build/site/fairyc.mjs";

if (!process.argv[2]) throw Error("Pass the Brownie C repository root");
const wasm = readFileSync(new URL("./build/site/fairyc.wasm", import.meta.url));
const api = await load("data:application/wasm;base64," + wasm.toString("base64"));
const dir = mkdtempSync(join(tmpdir(), "fairyc-abi5-"));
try {
    const exe = join(dir, "reference");
    const header = resolve(process.argv[2], "tools/abi5");
    execFileSync(process.env.CC || "cc", ["-std=c11", "-O2", "-I", header, "-x", "c", "-", "-o", exe], {
        input: `
#include <inttypes.h>
#include <stdio.h>
#include "cell_codec.h"
int main(void) {
    uint64_t s = UINT64_C(0x89abcdef01234567);
    for (unsigned i = 0; i < 1024; i++) {
        int64_t a = bc5_bits(s);
        s = s * UINT64_C(6364136223846793005) + 1;
        int64_t b = bc5_bits(s | 1);
        int64_t row[] = {a, b, bc5_add(a,b), bc5_sub(a,b), bc5_mul(a,b),
            bc5_div(a,b), bc5_rem(a,b), bc5_extend(a,1+i%64,(i/64)%2)};
        for (int j=0; j<8; j++) printf("%" PRId64 "%c", row[j], j==7?'\\n':' ');
    }
}
`});
    const rows = execFileSync(exe, {encoding:"utf8"}).trim().split("\n");
    if (rows.length !== 1024) throw Error("incomplete reference output");
    for (const [i, row] of rows.entries()) {
        const [a,b,...want] = row.split(" ").map(BigInt);
        const got = ["add","sub","mul","div","rem"].map(op => api["fairy_"+op](a,b));
        got.push(api.fairy_extend(a, 1+i%64, (i>>6)%2));
        if (got.length !== want.length || got.some((x,j) => x !== want[j]))
            throw Error("native/Wasm mismatch at row " + i);
    }
    console.log("1,024 native Brownie C rows match Wasm");
} finally {
    rmSync(dir, {recursive:true, force:true});
}
