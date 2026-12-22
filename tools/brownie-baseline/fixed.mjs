import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const {instance:{exports:e}}=await WebAssembly.instantiate(readFileSync('wasm/fairyc.wasm'));
e._initialize();
assert.equal(e.fairy_probe(),0);
const rows=readFileSync('native.txt','utf8').trim().split('\n');
assert.equal(rows.length,605);
for(const row of rows) {
    const [op,x,y,n,status]=row.split(' ').map(BigInt);
    const zero=op>=3n && y===0n;
    const exact=zero?0n:op===0n?x+y:op===1n?x-y:op===2n?x*y:op===3n?x/y:x%y;
    const expected=BigInt.asUintN(64,exact);
    assert.equal(n,expected,row);
    assert.equal(status,zero?2n:exact!==expected?1n:0n,row);
    assert.equal(BigInt.asUintN(64,e.fairy_calculate(Number(op),x,y)),expected,row);
    assert.equal(e.fairy_status(Number(op),x,y),Number(status),row);
}
console.log("PASS",rows.length,"fixed-width C / Wasm / BigInt cases including 22 zero divisors");
