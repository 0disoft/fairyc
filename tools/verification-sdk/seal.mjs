import assert from 'node:assert/strict';
import {readFileSync,writeFileSync} from 'node:fs';
import {join} from 'node:path';
import {pair,hash} from '../brownie-baseline/pair.mjs';
import {inventory,identity,inputs} from './verify.mjs';

const [root,revision,bundle]=process.argv.slice(2);
assert.equal(hash(readFileSync(bundle)),pair.controlManifest);
const compiler=identity(root);
assert.equal(compiler.revision,revision);
const {source}=await inputs(root);
const manifest={schema:'fairyc.verification-sdk/v1',compiler,source,files:inventory(root)};
writeFileSync(join(root,'manifest.json'),JSON.stringify(manifest,null,2)+'\n',{flag:'wx'});
