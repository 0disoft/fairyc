import {readFileSync} from "node:fs";
import {deepStrictEqual} from "node:assert";
import {verify} from "./verify.mjs";
const url="data:application/wasm;base64,"+readFileSync("fairyc.wasm").toString("base64");
const rows=await verify(url, process.argv[2] && readFileSync(process.argv[2],"utf8"));
if (process.argv[3]) deepStrictEqual(rows,readFileSync(process.argv[3],"utf8").trim().split("\n").map(line=>JSON.parse(line)));
console.log(rows);
