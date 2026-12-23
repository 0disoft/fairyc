// Trusted checkout only. Resolve the published compiler independently of the SDK.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {readFileSync,writeFileSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {releaseIdentity} from '../consumer-v4/decision.mjs';
import {verifyArchive} from '../release-downloads.mjs';
import {hash} from '../brownie-baseline/pair.mjs';
import {identity} from './verify.mjs';

export function bindRelease(index,release,tag) {
  assert.equal(index.schema,'fairyc.published-release/v1');
  assert.match(index.version,/^v\d+\.\d+\.\d+$/);
  assert.equal(release.product,index.version);
  assert.equal(release.revision,index.revision,'unpublished release revision');
  assert.equal(tag,index.revision,'release tag mismatch');
  for(const platform of ['linux/x64','win32/x64'])
    assert.equal(release.platforms[platform].archive,index.archives[platform].sha256,platform);
  return {product:index.version,revision:index.revision,sha256:release.platforms['linux/x64'].compiler};
}

export async function published(dir) {
  const index=JSON.parse(readFileSync(new URL('../../docs/ops/published-release.json',import.meta.url)));
  const release=await releaseIdentity(dir);
  const tag=execFileSync('git',['rev-parse','--verify','refs/tags/'+index.version+'^{commit}'],
    {cwd:import.meta.dirname,encoding:'utf8'}).trim();
  const compiler=bindRelease(index,release,tag);
  for(const platform of ['linux/x64','win32/x64']) await verifyArchive(dir,platform,index.archives[platform]);
  return {compiler,index};
}

if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  assert.ok([3,4].includes(process.argv.length),'published.mjs TRANSFER [NEW_KIT_ROOT]');
  const [dir,root]=process.argv.slice(2);
  const {compiler,index}=await published(dir);
  if(root) {
    const archive=join(dir,index.archives['linux/x64'].name);
    const bytes=execFileSync('tar',['-xOzf',archive,'fairyc'],{maxBuffer:128<<20});
    assert.equal(hash(bytes),compiler.sha256);
    writeFileSync(join(root,'bin/fairyc'),bytes,{flag:'wx',mode:0o755});
    assert.deepEqual(identity(root),compiler);
    writeFileSync(join(root,'inputs/published.json'),JSON.stringify(index,null,2)+'\n',{flag:'wx'});
  }
  console.log(JSON.stringify(compiler));
}
