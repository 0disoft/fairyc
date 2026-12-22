import {execFileSync} from 'node:child_process';
import assert from 'node:assert/strict';
import {test} from 'node:test';
import {mkdtempSync,rmSync,writeFileSync,mkdirSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {checkConsumerArchive,decide,measurements} from './transition.mjs';
import {summarize} from './compare.mjs';
import {hash} from './pair.mjs';

test('missing independent evidence holds and any required mismatch stops',()=>{
  const rows=[{required:true,status:'passed'},{required:false,status:'unsupported'}];
  assert.equal(decide(rows),'manual-review');
  for(const status of ['not-run','regression','in-progress','unsupported','failed'])
    assert.equal(decide([...rows,{required:true,status}]),status==='failed'?'stop':'hold');
});

test('three distinct alternating sets enforce the strict threshold and library identities',t=>{
  const root=mkdtempSync(join(tmpdir(),'fairyc-transition-'));
  t.after(()=>rmSync(root,{recursive:true,force:true}));
  const write=(name,data)=>writeFileSync(join(root,name),data);
  const base=Buffer.alloc(100),next=Buffer.alloc(105);
  write('control.so',base);
  write('candidate',next);
  const check=()=>measurements(root,join(root,'candidate'),hash(base),hash(next));
  function create(set,change,totals) {
    mkdirSync(join(root,set),{recursive:true});
    write(set+'.boot','12345678-1234-1234-1234-123456789012\nCpus_allowed_list: 2\n');
    write(set+'/libraries.sha256',hash(base)+'  old\n'+hash(next)+'  new\n');
    for(let i=1;i<=5;i++) {
      const values=i<=3?change:100;
      const pair=i%2?'100 '+values:values+' 100';
      const names=['shipping','checkout','ratio','eight'].flatMap(n=>['0-0','0-1','1-0','1-1'].map(m=>n+'-'+m));
      for(const name of ['checksum','header','packed']) names.push(name+'-65536',name+'-1048576');
      write(set+'/'+i+'.cpu',names.map(n=>(n+' '+pair+'\n').repeat(40)).join(''));
      // Vary only the last transaction to keep p95, preparation and RSS constant.
      const [control,candidate]=totals?.[i-1]??[10000,10000];
      const times=i%2?[control,candidate]:[candidate,control];
      for(const side of [0,1]) write(set+'/'+i+'.'+side+'.wall',
        '10 100 100\n'.repeat(99)+'10 '+(times[side]-9900)+' 100\n');
    }
    const summary=summarize(join(root,set),join(root,'control.so'),join(root,'candidate'));
    write(set+'/summary.json',JSON.stringify(summary));
  }
  create('1',105);create('2',104);create('3',103);
  assert.deepEqual(check().hold,[]);
  create('3',106);
  assert.equal(check().hold.length,22);
  create('3',105);
  assert.throws(check,/duplicate/);
  create('3',103);

  function throughput(totals,repeats,hold) {
    create('3',103,totals);
    const result=check();
    const metrics=result.sets[2].metrics;
    assert.deepEqual(metrics.transactionP95Ns,{base:100,next:100,repeats:0});
    assert.equal(metrics.transactionsPerSecond.repeats,repeats);
    assert.deepEqual(result.hold,hold);
    return metrics.transactionsPerSecond;
  }
  const boundary=throughput(Array(5).fill([19000,20000]),0,[]);
  assert.equal(boundary.next,boundary.base*0.95);
  const slow=[10000,11000],fast=[10000,10000],even=[20000,20000];
  const twice=throughput([slow,slow,fast,even,even],2,[]);
  assert.ok(twice.next<twice.base*0.95);
  throughput([slow,slow,slow,fast,fast],3,['transactionsPerSecond']);
  throughput([slow,slow,[20000,22000],[20000,10000],[20000,10000]],3,[]);

  create('3',103);
  assert.deepEqual(check().hold,[]);
  write('larger',Buffer.alloc(106));
  const larger=summarize(join(root,'3'),join(root,'control.so'),join(root,'larger'));
  assert.deepEqual(larger.hold,['libraryBytes']);
  write('candidate',base);
  assert.throws(check);
});

test('consumer rollback must exercise the paired native and web files',t=>{
  const dir=mkdtempSync(join(tmpdir(),'fairyc-rollback-'));
  t.after(()=>rmSync(dir,{recursive:true,force:true}));
  const archive=join(dir,'candidate.tar.gz');
  const files={'native/receipt.json':{sha256:hash('current')},'web/engine.wasm':{sha256:hash('paired')},
    'reference/receipt.json':{sha256:hash('reference')}};
  for(const name of ['native','web']) mkdirSync(join(dir,name));
  function check(native,web) {
    writeFileSync(join(dir,'native/receipt.json'),native);
    writeFileSync(join(dir,'web/engine.wasm'),web);
    execFileSync('tar',['-czf',archive,'-C',dir,'native','web']);
    checkConsumerArchive(archive,files);
  }
  check('current','paired');
  assert.throws(()=>check('previous','paired'),/native\/receipt.json/);
  assert.throws(()=>check('current','previous'),/web\/engine.wasm/);
});
