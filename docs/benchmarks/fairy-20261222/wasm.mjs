import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { cpSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';

const compiler = resolve(process.argv[2]);
const root = mkdtempSync(join(tmpdir(), 'fairy-wasm-pairs-'));
const env = { ...process.env, XDG_CACHE_HOME: join(root, 'cache') };
const profiles = {
  browser_scalar: ['version', 'add'],
  brownie_runtime: 'roundtrip word width add sub mul div rem extend'.split(' '),
};
try {
  for (const [name, exports] of Object.entries(profiles)) {
    const cwd = join(root, name);
    for (const file of ['fairy.toml', 'src']) {
      cpSync(join('examples', name, file), join(cwd, file), { recursive: true });
    }
    const output = 'build/bench.zip';
    const args = ['experimental', 'build-lib', '--target', 'wasm32-unknown-emscripten',
      '--cc', 'emcc', '--bindings', '--release',
      ...(name === 'brownie_runtime' ? ['--abi5-runtime'] : []),
      ...exports.flatMap(key => ['--export', 'main::' + key + '=fairy_' + key]), '--output', output];
    let reference;
    for (let pair = 0; pair <= 30; pair++) {
      for (const cached of (pair > 0 && pair % 2 === 0 ? [true, false] : [false, true])) {
        rmSync(join(cwd, output), { force: true });
        const start = performance.now();
        const log = execFileSync(compiler, cached ? [...args, '--cache'] : args, { cwd, env, encoding: 'utf8' });
        const ms = +(performance.now() - start).toFixed(3);
        const zip = readFileSync(join(cwd, output));
        reference ??= zip;
        assert.ok(reference.equals(zip), name + ' ZIP mismatch');
        const status = cached ? log.split('\n')[0] : 'uncached';
        if (cached) {
          assert.ok(status.startsWith('wasm cache: ' + (pair ? 'hit' : 'miss') +
            ', emcc_version=1, compile_link=' + (pair ? 0 : 1) + ', node_verify=1, cache_bytes='),
            status);
        }
        console.log(JSON.stringify({ name, pair, ms, status, bytes: zip.length,
          sha256: createHash('sha256').update(zip).digest('hex') }));
      }
    }
  }
} finally {
  rmSync(root, { recursive: true, force: true });
}
