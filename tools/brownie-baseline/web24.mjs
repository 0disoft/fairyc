// Execute a freshly produced local kit only. Pin the control before loading code.
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {readFileSync} from 'node:fs';
import {join} from 'node:path';
import {checkControl} from './review.mjs';
import {migrated} from './migrate24.mjs';
import {scalar} from './run.mjs';

assert.equal(process.argv.length,5,'usage: web24.mjs BUILD CONTROL PARITY');
const [root,file,parity]=process.argv.slice(2);
const control=JSON.parse(readFileSync(file));
checkControl(control);
const hash=data=>createHash('sha256').update(data).digest('hex');
const spec=readFileSync(parity);
assert.equal(hash(spec),control.identity.files['web/parity.json']);
const build=JSON.parse(readFileSync(join(root,'web-build.json')));
assert.equal(build.review,'29976e9819408c065cd4ec78de2d52117564211c515a0c87122823a20e5c8f87');
assert.equal(build.engine,migrated.engine);
assert.equal(build.lock,migrated.lock);
const asset=name=>{
  const data=readFileSync(join(root,name));
  assert.equal(hash(data),build.sha256[name]);
  return data;
};
const profile=JSON.parse(asset('engine-profile.json'));
assert.equal(profile.language,24);
assert.equal(profile.sdk,'2.2.0');
assert.equal(profile.compiledSDK,build.sdk);
assert.deepEqual(await scalar(asset('scalar.mjs'),asset('scalar.wasm'),JSON.parse(spec)),control.rows);

const {instance:{exports:e}}=await WebAssembly.instantiate(asset('fairyc.wasm'));
e.emscripten_stack_init();
e.__set_stack_limits(e.emscripten_stack_get_base(),16);
e._initialize();
function prepare(input){
  e.fairy_begin();
  for(const [i,b] of input.entries()) assert.equal(e.fairy_push(b),i+1);
  return [e.fairy_prepare(5),e.fairy_event(4),e.fairy_event(3)];
}
assert.deepEqual(prepare(Buffer.from('rule move_x(x: i32, dx: i32): i32 {\n    return x + dx\n}\n')),[0,0,0]);
const plan=e.fairy_generation();
assert.deepEqual(prepare([]),[1,0,0]);
assert.deepEqual(prepare([0xe2,0x82]),[3,1,0]);
assert.deepEqual(prepare([65,255]),[3,1,1]);
assert.deepEqual(prepare([0xc0,0x80]),[3,1,0]);
assert.equal(e.fairy_generation(),plan);
assert.equal(e.fairy_tick(plan,10,-3),0);
assert.deepEqual([e.fairy_event(0),e.fairy_event(2)],[7,5]);
assert.equal(e.fairy_tick(plan,2147483647,1),0);
assert.deepEqual([e.fairy_event(4),e.fairy_event(3),e.fairy_event(2)],[6,49,4]);
console.log('PASS language 24 scalar parity, malformed input, generation, movement and overflow');
