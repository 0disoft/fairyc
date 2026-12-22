// Local rehearsal only. The two input trees are read as data.
import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {mkdtempSync,mkdirSync,readFileSync,readdirSync,rmSync,writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join,resolve} from 'node:path';
import {checkControl,controlDigest} from './review.mjs';

assert.equal(process.argv.length,7,'usage: node migration.mjs FAIRYC CONTROL BROWNIE ENGINE REPORT');
const [cli,controlPath,root,engine,output]=process.argv.slice(2).map(x=>resolve(x));
const control=JSON.parse(readFileSync(controlPath));
checkControl(control);
const digest=x=>createHash('sha256').update(x).digest('hex');
const catalog=readFileSync(join(root,'docs/engineering/abi5-370-dependencies.csv'));
assert.equal(digest(catalog),'ef2cfb998b98112a20ffcc4c16d58991a77c113d98cb7ddf2a53ca5ee83333cd');
const files={'fairy.toml':readFileSync(join(engine,'fairy.toml'))};
const sources={};
for(const row of catalog.toString().trim().split(/\r?\n/).slice(1)) {
  const [module,path,,,,,,hash]=row.split(',');
  const name='src/'+module+'.fy';
  files[name]=readFileSync(join(engine,name));
  assert.equal(digest(files[name]),hash,name);
  const original=digest(readFileSync(join(root,path)));
  sources[name]={path,original,assembled:hash,identical:original===hash};
}
assert.deepEqual(readdirSync(join(engine,'src')).sort(),Object.keys(sources).map(s=>s.slice(4)).sort());
assert.equal(digest(Object.keys(files).sort().map(n=>digest(files[n])+'  '+n+'\n').join('')),control.identity.engine);
files['fairy.lock']=readFileSync(join(engine,'fairy.lock'));
assert.equal(digest(files['fairy.lock']),control.identity.files['engine/fairy.lock']);
const compiler=digest(readFileSync(cli));

function preview() {
  const cwd=mkdtempSync(join(tmpdir(),'fairyc-engine-'));
  try {
    mkdirSync(join(cwd,'src'));
    for(const [path,bytes] of Object.entries(files)) writeFileSync(join(cwd,path),bytes);
    const p=spawnSync(cli,['migrate','--from','1','--to','4','--check','--json','--trace'],
      {cwd,encoding:'utf8',timeout:120000,maxBuffer:8<<20});
    if(p.error) throw p.error;
    assert.equal(p.stderr,'');
    const chain=JSON.parse(p.stdout);
    assert.equal(chain.schema,'fairyc.migration-chain/v2');
    assert.equal(chain.ready,p.status===1);
    assert.ok([1,3,7].includes(p.status));
    assert.deepEqual(readdirSync(cwd).sort(),['fairy.lock','fairy.toml','src']);
    assert.deepEqual(readdirSync(join(cwd,'src')).sort(),Object.keys(sources).map(s=>s.slice(4)).sort());
    for(const [path,bytes] of Object.entries(files)) assert.ok(readFileSync(join(cwd,path)).equals(bytes),path);
    return {status:p.status,chain};
  } finally { rmSync(cwd,{recursive:true,force:true}); }
}

const result=preview();
assert.deepEqual(preview(),result,'migration differs across fresh directories');
assert.equal(digest(readFileSync(cli)),compiler);
writeFileSync(output,JSON.stringify({schema:'fairyc.brownie-migration/v1',control:controlDigest,
  compiler,sources,...result},null,2)+'\n',{flag:'wx'});
process.exitCode=result.status;
