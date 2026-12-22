import {readFileSync} from "node:fs";
import assert from "node:assert/strict";

const report={};
for(const target of ["native","wasm"]){
    const group={qualified:true};
    for(const fn of ["integrate","transform"]){
        const trials=[1,2,3].map(i=>readFileSync(fn+"-"+target+"-"+i+".csv","utf8")
            .trim().split("\n").map(s=>s.split(",").map(Number)));
        for(const n of [1,1000]){
            const rows=trials.map(t=>t.filter(r=>r[0]===n));
            for(const run of rows) assert.ok(run.length===50 && run.every(r=>r.length===3 &&
                r.every(x=>Number.isFinite(x)&&x>0)));
            const pair=rows.map(run=>[1,2].map(i=>run.map(r=>r[i]).sort((a,b)=>a-b)[47]));
            const [scalar,vector]=[0,1].map(i=>pair.map(p=>p[i]).sort((a,b)=>a-b)[1]);
            const pass=vector<=scalar*(n===1?1.05:0.85);
            group[fn+n]={p95ns:pair,scalar,vector,pass};
            group.qualified &&= pass;
        }
    }
    report[target]=group;
}
console.log(JSON.stringify(report,null,2));
