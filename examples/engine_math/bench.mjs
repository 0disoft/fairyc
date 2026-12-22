import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {pathToFileURL} from "node:url";
import {resolve} from "node:path";

const base=resolve(process.argv[2]);
const plans=["scalar","simd128"].map(mode=>JSON.parse(readFileSync(base+"-"+mode+"/batch.json")));
assert.deepEqual(plans[0],plans[1]);
const {input,output}=plans[0];
const sessions=[];
for(const mode of ["scalar","simd128"]){
    const {createBatch}=await import(pathToFileURL(base+"-"+mode+"/batch.mjs"));
    sessions.push(await createBatch());
}
function verify(n,special){
    const bytes=new Uint8Array(n*input.strideBytes);
    const bits=new Uint32Array(bytes.buffer), values=new Float32Array(bytes.buffer);
    const edge=[0,0x80000000,1,0x7f800000,0xff800000,0x7fc12345,0x7f7fffff];
    for(let i=0;i<bits.length;i++){
        values[i]=(i%59-29)*Math.fround(0.013);
        if(special) bits[i]=edge[i%7];
    }
    if(n && input.strideBytes===40){
        bits[3*n]=0xbf800000;
        bits[6*n]=0x3f800001;
        bits[9*n]=0x3f7fffff;
    }
    const out=sessions.map(()=>new Uint8Array(n*output.strideBytes));
    function run(side){
        const s=sessions[side];
        if(s.run(s.handle,n,bytes,out[side]).code) throw Error("batch failed");
    }
    run(0);run(1);
    const [a,b]=out.map(o=>new Uint32Array(o.buffer));
    if(n && input.strideBytes===40) assert.equal(a[4*n],0);
    for(let i=0;i<a.length;i++){
        if(i<n) assert.equal(a[i],0);
        if(a[i]!==b[i]) assert.ok(i>=n && (a[i]&0x7fffffff)>0x7f800000 && (b[i]&0x7fffffff)>0x7f800000);
    }
    return run;
}
for(const n of [0,1,2,3,4,5,6,7,8,15,16,17,1000,65535,65536]){
    verify(n,false);
    verify(n,true);
}
for(const n of [1,1000]){
    const run=verify(n,false), reps=n===1?10000:500;
    for(let sample=0;sample<70;sample++){
        const values=[];
        for(let k=0;k<2;k++){
            const side=k^(sample&1);
            const start=process.hrtime.bigint();
            for(let i=0;i<reps;i++) run(side);
            values[side]=(Number(process.hrtime.bigint()-start)/reps).toFixed(3);
        }
        if(sample>=20) console.log([n,...values].join(","));
    }
}
for(const s of sessions) s.close(s.handle);
