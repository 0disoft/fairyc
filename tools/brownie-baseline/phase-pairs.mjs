// Diagnostic only. Keep the unchanged release driver separate from extra clock reads.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {mkdirSync,readFileSync,writeFileSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';

const hash=file=>createHash('sha256').update(readFileSync(file)).digest('hex');
const median=a=>{const s=a.toSorted((x,y)=>x-y);return (s[19]+s[20])/2;};
const source=fileURLToPath(new URL('./latency.c',import.meta.url));

export function p95(text,columns){
  const rows=text.trim().split('\n').map(row=>row.split(' ').map(Number));
  assert.equal(rows.length,100);
  assert.ok(rows.every(row=>row.length===columns && row.every(n=>Number.isSafeInteger(n)&&n>=0)));
  return rows[0].map((_,i)=>rows.map(r=>r[i]).sort((a,b)=>a-b)[94]);
}

function run(sdk,base,next,out){
  const cpu=readFileSync('/proc/self/status','utf8').match(/^Cpus_allowed_list:\s*(.+)$/m)[1];
  assert.match(cpu,/^\d+$/,'pin this process to one CPU with taskset');
  const inputs=[source,join(sdk,'include/brownie_v5.h'),base,next];
  const hashes=inputs.map(hash);
  assert.notEqual(hashes[2],hashes[3]);
  mkdirSync(out);
  const report={schema:'fairyc.transaction-phases/v1',cpu,inputs,hashes,metrics:{}};
  for(const [mode,labels] of [['wall',['prepare','transaction']],['phases',['compile','approve','execute','drop']]]){
    const exe=join(out,mode);
    execFileSync('gcc',['-std=c11','-O2',...(mode==='phases'?['-DFC_PHASES']:[]),'-I'+join(sdk,'include'),source,'-ldl','-o',exe]);
    const results={control:[],candidate:[]};
    for(let i=0;i<40;i++){
      for(const kind of i%4<2?['control','candidate']:['candidate','control']){
        const pair=[];
        for(const side of i%2?[1,0]:[0,1]){
          const text=execFileSync(exe,[side && kind==='candidate'?next:base],{encoding:'utf8',timeout:30000});
          writeFileSync(join(out,[mode,kind,i,side].join('.')),text);
          pair[side]=p95(text,mode==='phases'?4:3);
        }
        results[kind].push(pair);
      }
    }
    for(const [j,label] of labels.entries()){
      const metric=report.metrics[label]={};
      for(const [kind,pairs] of Object.entries(results)){
        const ratios=pairs.map(([a,b])=>b[j]/a[j]);
        assert.ok(ratios.every(Number.isFinite));
        metric[kind]={beforeNs:median(pairs.map(p=>p[0][j])),afterNs:median(pairs.map(p=>p[1][j])),
          medianRatio:median(ratios),aboveFivePercent:ratios.filter(x=>x>1.05).length};
      }
    }
  }
  assert.deepEqual(inputs.map(hash),hashes);
  writeFileSync(join(out,'report.json'),JSON.stringify(report,null,2)+'\n');
  console.log(JSON.stringify(report.metrics.transaction));
}
if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)){
  assert.equal(process.argv.length,6,'usage: phase-pairs.mjs NATIVE_SDK BASE_SO NEXT_SO NEW_DIRECTORY');
  run(...process.argv.slice(2).map(x=>resolve(x)));
}
