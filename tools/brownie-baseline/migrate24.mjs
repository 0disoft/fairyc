// Reviewed conversion of the immutable Brownie 3.70 engine. The generic
// migrator must still reject undeclared effects in arbitrary projects.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {mkdirSync,readFileSync,readdirSync,writeFileSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {checkControl} from './review.mjs';

import {migrated} from "./pair.mjs";
export {migrated};
const hash=x=>createHash('sha256').update(x).digest('hex');
const read=(root,file)=>readFileSync(join(root,file));
const names=root=>['fairy.toml',...readdirSync(join(root,'src')).sort().map(n=>'src/'+n)];
export function verifyTree(root,engine,lock) {
  const rows=names(root).map(n=>hash(read(root,n))+'  '+n+'\n');
  assert.equal(hash(rows.join('')),engine,'unexpected engine source');
  assert.equal(hash(read(root,'fairy.lock')),lock,'unexpected engine lock');
}

export function checkTrace(trace) {
  assert.equal(trace.accepted,true);
  assert.equal(trace.language,'fairyc-language/24');
  assert.deepEqual(trace.diagnostics,[]);
  assert.deepEqual(trace.functions.filter(f=>f.effects.includes('alloc')).map(f=>f.function).sort(),
    ['$p1::source_snapshot::duplicate','$p1::source_snapshot::freeze_wide']);
}

if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  assert.equal(process.argv.length,6,'usage: migrate24.mjs FAIRYC CONTROL ENGINE NEW_DIRECTORY');
  const [cli,controlPath,engine,out]=process.argv.slice(2).map(x=>resolve(x));
  const control=JSON.parse(readFileSync(controlPath));
  checkControl(control);
  mkdirSync(out);
  mkdirSync(join(out,'src'));
  for(const name of [...names(engine),'fairy.lock'])
    writeFileSync(join(out,name),read(engine,name),{flag:'wx'});
  verifyTree(out,control.identity.engine,control.identity.files['engine/fairy.lock']);
  const run=(...args)=>execFileSync(cli,args,{cwd:out,encoding:'utf8',timeout:120000});
  for(const from of [1,2]) run('migrate','--from',String(from),'--to',String(from+1),'--write');
  const migrate=['migrate','--from','3','--to','4'];
  const plan=JSON.parse(run(...migrate,'--plan-effects','--json'));
  assert.equal(plan.schema,'fairyc.migration-effects/v1');
  assert.match(plan.planSha256,/^[a-f0-9]{64}$/);
  assert.deepEqual(plan.changes.map(({file,function:fn,effects,insert})=>[file,fn,effects,insert]),
    ['freeze_wide','duplicate'].map(name=>['src/source_snapshot.fy','$p1::source_snapshot::'+name,['alloc'],'@effects(alloc)\n']));
  run(...migrate,'--write','--accept-effects',plan.planSha256);
  verifyTree(out,migrated.engine,migrated.lock);
  run('check','--locked');
  const trace=JSON.parse(run('effects','--json','--trace'));
  checkTrace(trace);
  console.log(JSON.stringify(trace,null,2));
}
