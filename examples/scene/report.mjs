import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {readFileSync} from 'node:fs';
import {join} from 'node:path';
import {fileURLToPath} from 'node:url';

const hash=bytes=>createHash('sha256').update(bytes).digest('hex');

export function distribution(values) {
    assert(values.length>0 && values.every(x=>Number.isFinite(x) && x>=0));
    // Normalize subtraction noise below one nanosecond before the strict comparison.
    const sorted=values.map(x=>Math.round(x*1e6)/1e6).sort((a,b)=>a-b);
    const at=p=>sorted[Math.ceil(p*sorted.length)-1];
    const over=sorted.filter(x=>x>16.67).length;
    return {p50:at(.5),p99:at(.99),max:sorted.at(-1),over,percent:100*over/values.length};
}

function summarize(samples,timer) {
    const column=i=>samples.map(row=>row[i]);
    const visible=column(4);
    return {
        frames:samples.length,
        visibleMin:visible.reduce((x,y)=>Math.min(x,y)),
        visibleMax:visible.reduce((x,y)=>Math.max(x,y)),
        cpuMs:distribution(column(0)),
        uploadMs:distribution(column(1)),
        gpuMs:timer?distribution(column(2)):null,
        callbackIntervalMs:distribution(column(3))
    };
}

export function report(plan,runs) {
    const full=plan.mode==='full';
    assert(full || plan.mode==='pilot');
    assert.equal(plan.device,'0x46a3');
    assert.equal(plan.frames,full?10000:240);
    assert.equal(plan.warmup,60);
    assert.equal(runs.length,full?5:1);
    const fingerprint=hash(JSON.stringify(plan));
    const trials=runs.map((r,i)=>{
        assert.equal(r.plan,fingerprint);
        assert.equal(r.trial,i+1);
        assert.equal(r.chrome,runs[0].chrome);
        assert.equal(typeof r.timer,'boolean');
        assert.equal(r.timer,runs[0].timer);
        assert.equal(r.samples.length,plan.frames);
        assert.equal(r.published,plan.frames+plan.warmup);
        assert.equal(r.live,0);
        assert.equal(r.inFlight,0);
        assert(Number.isInteger(r.afterWarmup) && r.afterWarmup>0 &&
            Number.isInteger(r.resources) && r.resources>=r.afterWarmup);
        for(const [j,row] of r.samples.entries()) {
            assert.equal(row.length,5);
            if(!r.timer) assert.equal(row[2],null);
            assert(row[3]>0 && Number.isInteger(row[4]) && row[4]>0 && row[4]<10000);
            assert.equal(row[4],runs[0].samples[j][4],'visibility diverged');
        }
        return {trial:r.trial,resources:r.resources,createdAfterWarmup:r.resources-r.afterWarmup,
            live:r.live,inFlight:r.inFlight,published:r.published,...summarize(r.samples,r.timer)};
    });
    const total=summarize(runs.flatMap(r=>r.samples),runs[0].timer);
    return {schema:'fairyc.scene/v1',plan:fingerprint,device:plan.device,chrome:runs[0].chrome,
        mode:plan.mode,timestampQuery:runs[0].timer,trials,total,
        cadenceTargetMet:full?trials.every(r=>r.callbackIntervalMs.percent<=1):null};
}

if(process.argv[1]===fileURLToPath(import.meta.url)) {
    const dir=process.argv[2];
    const load=file=>JSON.parse(readFileSync(join(dir,file)));
    const plan=load('plan.json');
    const runs=Array.from({length:plan.mode==='full'?5:1},(_,i)=>load((i+1)+'.json'));
    console.log(JSON.stringify(report(plan,runs),null,2));
}
