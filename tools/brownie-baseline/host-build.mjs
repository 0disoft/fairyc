// Linux only. Input must be a trusted, locked workspace with a reference image.
import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import {cpSync,mkdirSync,readFileSync,writeFileSync,rmSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {createHash} from 'node:crypto';
import {cpus} from 'node:os';

const [cli,root,out]=process.argv.slice(2,5).map(p=>resolve(p));
const count=Number(process.argv[5]??30);
const mode=process.argv[6]??'development';
const cached=process.argv[7]==="--cache";
assert.ok(process.argv.length<=7 || (cached && process.argv.length===8));
assert.ok(['development','release'].includes(mode));
assert.ok(Number.isSafeInteger(count) && count>0);
const hash=b=>createHash('sha256').update(b).digest('hex');
const manifest=JSON.parse(readFileSync(join(root,'fairy.host.json')));
const file=manifest.profile==='brownie-abi5'?'libbrownie.so.5':'test.so';
const reference=hash(readFileSync(join(root,'build',file)));
const unit=manifest.sources.at(-1);
assert.match(unit,/^[A-Za-z0-9_][A-Za-z0-9_.-]*\.c$/);
mkdirSync(out);
writeFileSync(join(out,'environment.json'),JSON.stringify({profile:manifest.profile,mode,cached,count,reference,
  compiler:hash(readFileSync(cli)),cpu:cpus()[0].model,node:process.version},null,2));
for(let i=1;i<=count;i++){
  const cwd=join(out,'work');
  const env=cached?{...process.env,XDG_CACHE_HOME:join(cwd,"cache")}:process.env;
  mkdirSync(cwd);
  for(const name of ['fairy.toml','fairy.lock','fairy.host.json','src','host'])
    cpSync(join(root,name),join(cwd,name),{recursive:true});
  const output=join(cwd,'build',file);
  for(const phase of ['first','unchanged','edited']){
    if(phase==='edited') writeFileSync(join(cwd,'host',unit),'\n/* input change */\n',{flag:'a'});
    const args=['build-lib','--host-library','--locked','--output','build/'+file,'--explain-build','--json'];
    if(mode==='release') args.push('--release');
    if(cached) args.push('--cache');
    if(phase!=='first') args.push('--compare-build','build/first.json');
    const start=performance.now();
    const result=spawnSync(cli,args,{cwd,env,encoding:'utf8',timeout:330000});
    const elapsedMs=performance.now()-start;
    if(result.error) throw result.error;
    assert.equal(result.signal,null);
    assert.equal(result.status,phase==='edited'?6:0,result.stderr);
    const report=JSON.parse(result.stdout);
    assert.equal(report.schema,'fairyc.host-build/v1');
    if(cached){
      assert.equal(report.cache.status,"enabled");
      assert.equal(report.preprocess.calls,manifest.sources.length+1);
      assert.equal(report.compile.calls,phase==="first"?manifest.sources.length+1:phase==="edited"?1:0);
      assert.equal(report.link.calls,phase==="unchanged"?0:1);
      if(phase==="unchanged") assert.equal(report.cache.image,"hit");
    }
    assert.equal(report.comparison,({first:'unavailable',unchanged:'unchanged',edited:'changed'})[phase]);
    assert.equal(hash(readFileSync(output)),reference);
    if(phase==='first') writeFileSync(join(cwd,'build/first.json'),result.stdout);
    if(phase==='edited'){
      assert.equal(report.status,'lock_mismatch');
      assert.ok(report.changes.includes('source:'+unit));
    } else {
      assert.equal(report.status,'published');
      assert.equal(report.imageSha256,reference);
    }
    writeFileSync(join(out,i+'-'+phase+'.json'),JSON.stringify({i,phase,elapsedMs,report})+'\n',{flag:'wx'});
    console.log(i,phase,elapsedMs.toFixed(1));
  }
  rmSync(cwd,{recursive:true});
}
