// Reviewed conversion of the immutable Brownie 3.70 engine. The generic
// migrator must still reject undeclared effects in arbitrary projects.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {mkdirSync,readFileSync,readdirSync,writeFileSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {checkControl} from './review.mjs';

export const migrated={
  language:24,
  engine:'d2716d8f26ebd278334a49438bf823cbbc807e39d91515960857b3ed6872a5e3',
  lock:'d69d7762693c3e9a08b506b5cd0bbc7793148df93e63389f65525079e49fb602',
  sdk:'fypi1-sha256-a334814e990087dd4c338793377d032edaef06ec9b8a53a11487c2a34271f306'
};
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
  // Language 23 cannot express alloc. Review both declarations together
  // with the edition switch, then check the exact resulting lock and tree.
  const file='src/source_snapshot.fy';
  let source=read(out,file).toString();
  for(const name of ['duplicate','freeze_wide'])
    source=source.replace('\nexport '+name+'(', '\n@effects(alloc)\nexport '+name+'(');
  writeFileSync(join(out,file),source);
  writeFileSync(join(out,'fairy.toml'),read(out,'fairy.toml').toString().replace('language/23','language/24'));
  run('lock');
  verifyTree(out,migrated.engine,migrated.lock);
  run('check','--locked');
  const trace=JSON.parse(run('effects','--json','--trace'));
  checkTrace(trace);
  console.log(JSON.stringify(trace,null,2));
}
