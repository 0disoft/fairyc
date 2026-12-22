import test from 'node:test';
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {distribution,report} from './report.mjs';

function fixture(mode='pilot') {
    const plan={mode,device:'0x46a3',frames:mode==='pilot'?240:10000,warmup:60};
    const runs=Array.from({length:mode==='pilot'?1:5},(_,i)=>({
        trial:i+1,chrome:'fixture',timer:false,plan:createHash('sha256').update(JSON.stringify(plan)).digest('hex'),
        samples:Array.from({length:plan.frames},()=>[.5,.1,null,16.67,130]),
        resources:3,afterWarmup:3,published:plan.frames+60,inFlight:0,live:0
    }));
    return {plan,runs};
}

test('nearest rank and strict interval budget at nanosecond precision',()=>{
    const d=distribution([...Array(99).fill(16.67),16.6701]);
    assert.equal(d.p99,16.67);
    assert.equal(d.percent,1);
    assert.equal(distribution([16.67000002,16.670001]).over,1);
    assert.throws(()=>distribution([null]));
});

test('a pilot or unsupported GPU timer cannot manufacture evidence',()=>{
    const {plan,runs}=fixture();
    const r=report(plan,runs);
    assert.equal(r.cadenceTargetMet,null);
    assert.equal(r.total.gpuMs,null);
    runs[0].timer=true;
    assert.throws(()=>report(plan,runs));
});

test('reject missing trials, stale results, leaks, visibility drift and partial publication',()=>{
    const {plan,runs}=fixture('full');
    assert.throws(()=>report(plan,runs.slice(0,4)));
    for(const edit of [r=>r.live++,r=>r.inFlight++,r=>r.published--,r=>r.trial--,
        r=>r.plan='different',r=>r.samples.pop(),r=>r.samples[0][4]++]) {
        const invalid=[structuredClone(runs[0]),...runs.slice(1)];
        edit(invalid[0]);
        assert.throws(()=>report(plan,invalid));
    }
});

test('a slow trial cannot be hidden by pooling five processes',()=>{
    const {plan,runs}=fixture('full');
    for(let i=0;i<100;i++) runs[3].samples[i][3]=18;
    assert.equal(report(plan,runs).cadenceTargetMet,true);
    runs[3].samples[100][3]=18;
    const r=report(plan,runs);
    assert.equal(r.cadenceTargetMet,false);
    assert(r.total.callbackIntervalMs.percent<1);
});
