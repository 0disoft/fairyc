import assert from 'node:assert/strict';
import {readFileSync,statSync} from 'node:fs';
import {join} from 'node:path';

const [dir,control,candidate]=process.argv.slice(2);
const lines=file=>readFileSync(join(dir,file),'utf8').trim().split('\n').map(line=>line.split(' '));
function median(values) {
  const sorted=values.toSorted((a,b)=>a-b);
  return (sorted[Math.floor((sorted.length-1)/2)]+sorted[Math.floor(sorted.length/2)])/2;
}
const results=new Map();
function record(name,round,pair) {
  assert.equal(pair.length,2);
  assert.ok(pair.every(x=>Number.isFinite(x)&&x>0));
  if(round%2===0) pair.reverse();
  if(!results.has(name)) results.set(name,[]);
  const samples=results.get(name);
  assert.equal(samples.length,round-1);
  samples.push(pair);
}
for(let round=1;round<=5;round++) {
  const groups=Map.groupBy(lines(round+'.cpu'),row=>row[0]);
  assert.equal(groups.size,22);
  for(const [name,rows] of groups) {
    assert.equal(rows.length,40);
    assert.ok(rows.every(r=>r.length===3&&r.slice(1).every(v=>Number.isFinite(+v)&&+v>0)));
    record(name,round,[1,2].map(i=>median(rows.map(r=>+r[i]))));
  }
  const wall=[0,1].map(i=>lines(round+'.'+i+'.wall').map(r=>r.map(Number)));
  for(const rows of wall) {
    assert.equal(rows.length,100);
    assert.ok(rows.every(r=>r.length===3&&r.every(v=>Number.isFinite(v)&&v>0)&&r[1]>=r[0]));
  }
  record('prepareNs',round,wall.map(rows=>median(rows.map(r=>r[0]))));
  record('transactionP95Ns',round,wall.map(rows=>rows.map(r=>r[1]).sort((a,b)=>a-b)[94]));
  record('peakRSSKiB',round,wall.map(rows=>rows[0][2]));
  record('transactionsPerSecond',round,wall.map(rows=>1e11/rows.reduce((s,r)=>s+r[1],0)));
}
const metrics={},hold=[];
for(const [name,rows] of results) {
  const [base,next]=[0,1].map(i=>median(rows.map(r=>r[i])));
  const direction=name==='transactionsPerSecond'?-1:1;
  const worse=(a,b)=>direction*(b/a-1)>0.05;
  const repeats=rows.filter(([a,b])=>worse(a,b)).length;
  if(worse(base,next)&&repeats>=3) hold.push(name);
  metrics[name]={base,next,repeats};
}
const libraryBytes=[control,candidate].map(p=>statSync(p).size);
if(libraryBytes[1]>1.05*libraryBytes[0]) hold.push('libraryBytes');
console.log(JSON.stringify({schema:'fairyc.brownie-comparison/v1',libraryBytes,metrics,hold},null,2));
