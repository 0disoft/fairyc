// Ubuntu AMD64. Run from the repository root with a freshly built fairyc.
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';

const compiler = resolve(process.argv[2]);
const root = mkdtempSync(join(tmpdir(), 'fairyc-parity-'));
const options = { cwd: root, timeout: 120000, encoding: 'utf8',
  env: { ...process.env, XDG_CACHE_HOME: join(root, 'cache') } };
const wasm = ['experimental', 'build-lib', '--target', 'wasm32-unknown-emscripten',
  '--cc', 'emcc', '--release', '--output', 'build/library.zip'];
const native = ['c', 'native'].map(backend => ['build', '--release', '--backend', backend]);
const main = text => writeFileSync(join(root, 'src/main.fy'), text);
const example = name => readFileSync('examples/' + name + '/src/main.fy', 'utf8');

function runNative(status, builds = native) {
  const exe = join(root, 'build/f32-math');
  for (const args of builds) {
    rmSync(exe, { force: true });
    const log = execFileSync(compiler, args, options);
    assert.match(log, args.at(-1) === 'native' ? /LLVM/ : /x86_64-linux-gnu, release/);
    const result = spawnSync(exe, [], options);
    assert.ifError(result.error);
    assert.equal(result.status, status, args.at(-1) + ' ' + result.stderr);
  }
}

function library(name, exports, flags = []) {
  const dir = join(root, name);
  const zip = join(root, 'build/library.zip');
  rmSync(zip, { force: true });
  execFileSync(compiler, [...wasm, ...flags, ...exports.flatMap(key =>
    ['--export', 'main::' + key + '=fairy_' + key])], options);
  execFileSync('unzip', ['-q', zip, '-d', dir], options);
  return 'data:application/wasm;base64,' + readFileSync(join(dir, 'fairyc.wasm')).toString('base64');
}

function reject(args, reason) {
  const result = spawnSync(compiler, args, options);
  assert.ifError(result.error);
  assert.ok(result.status > 0, result.stdout);
  assert.match(result.stderr, reason);
}

try {
  mkdirSync(join(root, 'src'));
  copyFileSync('examples/f32_math/fairy.toml', join(root, 'fairy.toml'));
  const traps = [
    ['overflow', '2147483647 + x', 130],
    ['divide', '42 / (x - 1)', 131],
    ['signed_divide', '-2147483648 / -x', 132],
    ['shift', 'x << 32', 133],
    ['shift_overflow', 'x << 31', 130],
  ];
  const sprite = `@layout(C)
struct Sprite {
    x: i32
    y: i32
    width: i32
    height: i32
}
static_assert(size_of(Sprite) == 16)
static_assert(align_of(Sprite) == 4)
static_assert(offset_of(Sprite, x) == 0)
static_assert(offset_of(Sprite, y) == 4)
static_assert(offset_of(Sprite, width) == 8)
static_assert(offset_of(Sprite, height) == 12)
`;
  const functions = sprite + traps.map(([name, expr]) =>
    'export ' + name + '(x: i32) -> i32 { return ' + expr + ' }').join('\n');
  for (const [name, , status] of traps) {
    main(functions + '\nmain() -> i32 { return ' + name + '(1) }\n');
    runNative(status);
  }
  const url = library('traps', traps.map(([name]) => name));
  const { load } = await import(pathToFileURL(join(root, 'traps/fairyc.mjs')));
  for (const [name] of traps) {
    const api = await load(url);
    assert.throws(() => api['fairy_' + name](1), WebAssembly.RuntimeError);
  }
  console.log('PASS five integer traps');
  for (const [name, exports, status] of [
    ['f32_math', ['div', 'signed', 'unsigned', 'rounded', 'calc'], 42],
    ['f32_storage', ['sample'], 0],
  ]) {
    main(example(name));
    runNative(status);
    const url = library(name, exports, ['--f32-bits']);
    const verifier = join(root, name, 'verify.mjs');
    copyFileSync('examples/' + name + '/verify.mjs', verifier);
    const { verify } = await import(pathToFileURL(verifier));
    console.log('PASS', name, await verify(url));
  }
  main(`@layout(C)
struct Pair {
    x: f32
    y: f32
}
static_assert(size_of(Pair) == 8)
static_assert(align_of(Pair) == 4)
static_assert(offset_of(Pair, y) == 4)
export pair(x: f32) -> i32 {
    p := Pair { x: x, y: 41.0 }
    return (p.x + p.y) as i32
}
main() -> i32 { return pair(1.0) }
`);
  runNative(42, [native[0]]);
  reject(native[1], /unsupported native ABI type f32/);
  const pairURL = library('pair', ['pair'], ['--f32-bits']);
  const pairLoader = await import(pathToFileURL(join(root, 'pair/fairyc.mjs')));
  const pair = await pairLoader.load(pairURL);
  assert.equal(pair.fairy_pair(0x3f800000), 42);
  console.log('PASS record layouts and LLVM ABI exclusion');

  main('export wide(x: f64) -> f64 { return x }\nmain() -> i32 { assert(wide(-0.0) == 0.0)\n return 42 }\n');
  runNative(42);
  const wide = [...wasm, '--f32-bits', '--export', 'main::wide=fairy_wide'];
  rmSync(join(root, 'build/library.zip'));
  reject(wide, /do not support f64/);
  assert.ok(!existsSync(join(root, 'build/library.zip')));
  main('export wide(x: f64) -> f64 { return x + x }\nmain() -> i32 { return 0 }\n');
  for (const args of [...native, wide]) reject(args, /checked arithmetic on f64/);
  console.log('PASS f64 storage and exclusions');
} finally {
  rmSync(root, { recursive: true, force: true });
}
