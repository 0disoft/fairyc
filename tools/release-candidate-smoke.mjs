import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { cpSync, lstatSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, realpathSync, writeFileSync } from 'node:fs';
import { isAbsolute, join, relative } from 'node:path';
import { pathToFileURL } from 'node:url';
import { distributionLinkerFlags } from './release-version.mjs';
import { lspProbeInput, verifyLspProbe } from './windows-preview/lsp-probe.mjs';

const [installedFlag, installed, versionFlag, version, revisionFlag, revision] = process.argv.slice(2);
assert.ok(process.argv.length === 8 && installedFlag === '--installed' && versionFlag === '--release-version' &&
  revisionFlag === '--revision' && isAbsolute(installed) && /^[0-9a-f]{40}$/u.test(revision),
  'usage: node tools/release-candidate-smoke.mjs --installed <absolute-extracted-directory> --release-version <tag> --revision <full-commit>');
distributionLinkerFlags(version);
const windows = process.platform === 'win32';
assert.ok(windows || process.platform === 'linux', 'requires Windows or Linux');
assert.equal(process.arch, 'x64', 'requires AMD64');
const repo = realpathSync(join(import.meta.dirname, '..'));
assert.equal(realpathSync(process.cwd()), repo, 'run from compiler repository');
const install = realpathSync(installed);
const extension = windows ? '.exe' : '';
const compiler = 'fairyc' + extension;
const server = 'fairyc-lsp' + extension;
const manifest = 'SHA256SUMS.txt';
const files = [compiler, server, 'README.txt', 'LICENSE', 'LICENSING.md', 'THIRD_PARTY_NOTICES.md', 'GO-LICENSE.txt'];
assert.deepEqual(readdirSync(install).sort(), [...files, manifest].sort(), 'unexpected installation contents');
const hashes = new Map();
assert.ok(lstatSync(join(install, manifest)).isFile(), 'expected a regular checksum manifest');
assert.ok(lstatSync(join(install, manifest)).size <= 4096, 'oversized checksum manifest');
for (const line of readFileSync(join(install, manifest), 'utf8').trimEnd().split(/\r?\n/u)) {
  const match = /^([0-9a-f]{64})  ([A-Za-z0-9_.-]+)$/u.exec(line);
  assert.ok(match && files.includes(match[2]) && !hashes.has(match[2]), 'invalid or duplicate installed checksum');
  const path = join(install, match[2]);
  assert.ok(lstatSync(path).isFile(), match[2] + ' must be a regular file');
  const actual = createHash('sha256').update(readFileSync(path)).digest('hex');
  assert.equal(actual, match[1], match[2] + ' checksum differs');
  hashes.set(match[2], actual);
}
assert.equal(hashes.size, files.length, 'missing installed checksum');

const cache = join(repo, '.cache');
mkdirSync(cache, { recursive: true });
const root = mkdtempSync(join(cache, 'release-candidate-smoke-'));
console.log('Validation logs: ' + relative(repo, root));
const steps = [];
const exe = join(install, compiler);
const lsp = join(install, server);
const env = { ...process.env, FAIRYC_RELEASE_COMPILER: exe, CGO_ENABLED: '0' };
function run(name, binary, args, { cwd = repo, input = '', timeout = 60_000 } = {}) {
  const start = Date.now();
  const result = spawnSync(binary, args, {
    cwd, env, input, timeout, encoding: 'utf8', windowsHide: true, maxBuffer: 4 * 1024 * 1024,
  });
  const log = name + '.log';
  writeFileSync(join(root, log), (result.stdout ?? '') + (result.stderr ?? ''), { flag: 'wx' });
  if (result.error) throw result.error;
  assert.equal(result.status, 0, `${name} failed. See ${join(root, log)}`);
  steps.push({ name, elapsed_ms: Date.now() - start, log });
  console.log('PASS ' + name);
  return result.stdout;
}

assert.equal(run('source-revision', 'git', ['rev-parse', 'HEAD']).trim(), revision);
const identity = run('compiler-identity', exe, ['--version']);
assert.ok(identity.endsWith(`revision: ${revision}\nmodified: false\n`), 'candidate source revision or cleanliness differs');
assert.equal(run('compiler-release', exe, ['--release-version']), version + '\n');
assert.equal(run('lsp-release', lsp, ['--release-version']), version + '\n');
const doctor = run('doctor', exe, ['doctor']);
verifyLspProbe(run('lsp-protocol', lsp, [], { cwd: root, input: lspProbeInput(pathToFileURL(root).href) }));
run('installed-starter', process.execPath, ['tools/starter-smoke.mjs', '--installed', exe], { timeout: 240_000 });
const cases = [
  'ReleaseInstalledLockedWorkspace',
  'ReleaseInstalledCheckCache',
  'TaskManagerInstalledNativeSmoke',
  'CABIInstalledBundle',
  'ReleaseInstalledLockedOfflineFetch',
  'EditorUsesLockedSDKAcrossUnsavedEdits',
];
const tests = run('installed-regressions', 'go', [
  'test', '-mod=readonly', '-count=1', '-timeout', '8m', '-v', './internal/cli', './internal/languageserver',
  '-run', '^Test(' + cases.join('|') + ')$',
], { timeout: 540_000 });
for (const test of cases) {
  assert.ok(tests.includes('--- PASS: Test' + test + ' ('), 'required test did not pass: ' + test);
}
const packet = join(root, 'packet-ledger');
mkdirSync(packet);
for (const name of ['fairy.toml', 'fairy.lock', 'src', 'verify.py']) {
  cpSync(join(repo, 'examples', 'packet_ledger', name), join(packet, name), { recursive: true });
}
const corpus = run('packet-ledger', windows ? 'python' : 'python3', ['-B', 'verify.py', '--full', '--fairyc', exe], {
  cwd: packet, timeout: 480_000,
});
const results = corpus.split(/\r?\n/u).filter(line => /^(development|release): /u.test(line));
assert.equal(results.length, 4, 'expected full corpus and fragmented input results for both profiles');
for (const line of results) console.log(line);
const receipt = {
  schema: 'fairyc.release-candidate-smoke/v1',
  release_version: version,
  revision,
  platform: process.platform + '/' + process.arch,
  doctor: doctor.trimEnd(),
  files_sha256: Object.fromEntries(hashes),
  packet_ledger: results,
  steps,
};
const receiptPath = join(root, 'receipt.json');
writeFileSync(receiptPath, JSON.stringify(receipt, null, 2) + '\n', { flag: 'wx' });
console.log(JSON.stringify({ receipt: relative(repo, receiptPath), version, revision }));
