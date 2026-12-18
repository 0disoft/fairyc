import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, realpathSync, statSync, writeFileSync } from 'node:fs';
import { isAbsolute, resolve, join, relative } from 'node:path';
import { spawnSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { distributionLinkerFlags } from './release-version.mjs';
import { lspProbeInput, verifyLspProbe } from './windows-preview/lsp-probe.mjs';

const args = process.argv.slice(2);
const packageLocal = args[0] === '--package-local' &&
  (args.length === 1 || (args.length === 3 && args[1] === '--release-version'));
const installed = args.length === 2 && args[0] === '--installed';
assert.ok(args.length === 0 || packageLocal || installed,
  'usage: node tools/starter-smoke.mjs [--package-local [--release-version <tag>] | --installed <absolute-path>]');
const releaseVersion = packageLocal ? args[2] : undefined;
// Distribution builds omit compiler debugging data; ordinary development builds keep it.
const buildFlags = packageLocal ? ['-trimpath', distributionLinkerFlags(releaseVersion)] : [];
const windows = process.platform === 'win32';
assert.ok(windows || (installed && process.platform === 'linux'),
  'requires Windows or Linux with --installed');
assert.equal(process.arch, 'x64', 'requires AMD64');
const repo = resolve(import.meta.dirname, '..');
assert.equal(resolve(process.cwd()), repo, 'run from compiler repository');
if (installed) assert.ok(isAbsolute(args[1]), '--installed requires an absolute executable path');
const installedExe = installed ? realpathSync(args[1]) : undefined;
if (installedExe) assert.ok(statSync(installedExe).isFile(), '--installed requires a compiler executable file');
const cache = join(repo, '.cache');
mkdirSync(cache, { recursive: true });
const root = mkdtempSync(join(cache, 'starter-smoke-'));
const scratch = join(root, 'scratch');
mkdirSync(scratch);
assert.deepEqual(readdirSync(scratch), []);
let exe = installedExe ?? join(root, 'fairyc.exe');
const deadline = Date.now() + 210_000;
const steps = [];
function command(name, binary, args, cwd, timeout = 45_000, input = '') {
  const remaining = Math.min(timeout, deadline - Date.now());
  assert.ok(remaining > 0, 'workflow deadline exceeded');
  const started = Date.now();
  const result = spawnSync(binary, args, {
    cwd, shell: false, windowsHide: true, input, encoding: 'utf8',
    timeout: remaining, maxBuffer: 1024 * 1024,
    env: { ...process.env, TEMP: root, TMP: root, ...(installed ? { TMPDIR: root } : {}) },
  });
  if (result.error) throw result.error;
  assert.equal(result.status, 0, `${name}: ${result.stderr}\n${result.stdout}`);
  assert.equal(result.stderr, '', `${name} stderr`);
  const step = { name, exit: result.status, elapsed_ms: Date.now() - started, stdout: result.stdout };
  steps.push(step);
  console.log(JSON.stringify(step));
  return result.stdout;
}
const sha = path => createHash('sha256').update(readFileSync(path)).digest('hex');
if (!installed) {
  command('build', 'bun', ['tools/run-go.ts', 'build', '-mod=readonly', ...buildFlags, '-o', exe, './cmd/fairyc'], repo, 60_000);
}
const executableHash = sha(exe);
let buildIdentity;
if (!installed) {
  const buildMetadata = command('build-metadata', 'bun', ['tools/run-go.ts', 'version', '-m', exe], repo);
  const goVersion = buildMetadata.match(/\bgo1\.\d+(?:\.\d+)?\b/u)?.[0];
  const vcsRevision = buildMetadata.match(/\bvcs\.revision=([0-9a-f]{40})\b/u)?.[1];
  const vcsModified = buildMetadata.match(/\bvcs\.modified=(true|false)\b/u)?.[1];
  assert.ok(goVersion && vcsRevision && vcsModified, 'missing Go build identity');
  buildIdentity = { build_flags: buildFlags, go_version: goVersion,
    vcs_revision: vcsRevision, vcs_modified: vcsModified === 'true', release_version: releaseVersion };
}
let archive, previewChecksumsHash, lsp, lspHash, lspBytes;
if (packageLocal) {
  const { go_version: goVersion, vcs_revision: vcsRevision, vcs_modified: vcsModified } = buildIdentity;
  assert.equal(vcsModified, false, 'package a clean commit so the candidate has an exact source identity');
  lsp = join(root, 'fairyc-lsp.exe');
  command('lsp-build', 'bun', ['tools/run-go.ts', 'build', '-mod=readonly', ...buildFlags, '-o', lsp, './cmd/fairyc-lsp'], repo, 60_000);
  const lspMetadata = command('lsp-build-metadata', 'bun', ['tools/run-go.ts', 'version', '-m', lsp], repo);
  for (const identity of [goVersion, `vcs.revision=${vcsRevision}`, 'vcs.modified=false', 'CGO_ENABLED=0']) {
    assert.ok(lspMetadata.includes(identity), `LSP build identity differs: ${identity}`);
  }
  lspHash = sha(lsp);
  lspBytes = statSync(lsp).size;
  const notice = readFileSync(join(repo, 'THIRD_PARTY_NOTICES.md'), 'utf8');
  assert.ok(notice.includes(`- Toolchain inspected: Go ${goVersion.slice(2)} (Windows AMD64, CGO disabled)`),
    'Go notice does not match the compiler build');
  const goRoot = command('go-root', 'bun', ['tools/run-go.ts', 'env', 'GOROOT'], repo).trim();
  assert.equal(sha(join(goRoot, 'LICENSE')), sha(join(repo, 'GO-LICENSE.txt')),
    'bundled Go license differs from the build toolchain');
  const stage = join(root, 'stage');
  const extracted = join(root, 'extracted');
  mkdirSync(stage);
  copyFileSync(exe, join(stage, 'fairyc.exe'));
  copyFileSync(lsp, join(stage, 'fairyc-lsp.exe'));
  copyFileSync(join(repo, 'docs/ops/windows-preview-README.txt'), join(stage, 'README.txt'));
  const notices = ['LICENSE', 'LICENSING.md', 'THIRD_PARTY_NOTICES.md', 'GO-LICENSE.txt'];
  for (const name of notices) copyFileSync(join(repo, name), join(stage, name));
  const entries = ['README.txt', 'fairyc.exe', 'fairyc-lsp.exe', ...notices];
  const hashes = entries.map(name => sha(join(stage, name)));
  writeFileSync(join(stage, 'SHA256SUMS.txt'), entries.map((name, i) => `${hashes[i]}  ${name}`).join('\n') + '\n', { flag: 'wx' });
  const checksumHash = sha(join(stage, 'SHA256SUMS.txt'));
  previewChecksumsHash = checksumHash;
  const archiveName = 'fairyc-windows-amd64-preview-candidate.zip';
  archive = join(root, archiveName);
  // Paths originate exclusively from this run's unique cache directory. Avoid
  // interpolated shell paths, overwrites, deletion and external archive inputs.
  process.env.FAIRYC_PREVIEW_STAGE = stage;
  process.env.FAIRYC_PREVIEW_ZIP = archive;
  process.env.FAIRYC_PREVIEW_EXTRACTED = extracted;
  command('zip-roundtrip', 'powershell.exe', ['-NoProfile', '-NonInteractive', '-Command',
    "$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.IO.Compression.FileSystem; " +
    "[IO.Compression.ZipFile]::CreateFromDirectory($env:FAIRYC_PREVIEW_STAGE, $env:FAIRYC_PREVIEW_ZIP); " +
    "[IO.Compression.ZipFile]::ExtractToDirectory($env:FAIRYC_PREVIEW_ZIP, $env:FAIRYC_PREVIEW_EXTRACTED)"], repo);
  delete process.env.FAIRYC_PREVIEW_STAGE;
  delete process.env.FAIRYC_PREVIEW_ZIP;
  delete process.env.FAIRYC_PREVIEW_EXTRACTED;
  assert.deepEqual(readdirSync(extracted).sort(), [...entries, 'SHA256SUMS.txt'].sort());
  assert.deepEqual(entries.map(name => sha(join(extracted, name))), hashes, 'ZIP changed contents');
  assert.equal(sha(join(extracted, 'SHA256SUMS.txt')), checksumHash);
  writeFileSync(archive + '.sha256', `${sha(archive)}  ${archiveName}\n`, { flag: 'wx' });
  exe = join(extracted, 'fairyc.exe');
  lsp = join(extracted, 'fairyc-lsp.exe');
  assert.match(command('lsp-version', lsp, ['--version'], scratch), /^fairyc-lsp \d+\.\d+\.\d+\r?\n$/u);
  verifyLspProbe(command('lsp-protocol', lsp, [], scratch, 15_000, lspProbeInput(pathToFileURL(scratch).href)));
  if (releaseVersion !== undefined) {
    assert.equal(command('release-version', exe, ['--release-version'], scratch), `${releaseVersion}\n`);
    assert.equal(command('lsp-release-version', lsp, ['--release-version'], scratch), `${releaseVersion}\n`);
  }
}
const nativeTarget = windows ? 'x86_64-windows-msvc' : 'x86_64-linux-gnu';
if (installed) {
  assert.match(command('version', exe, ['--version'], scratch), /^Fairy C Stage 0\nproduct: \S+\ncompiler: .+\n/u);
  const report = command('doctor', exe, ['doctor'], scratch).split('\n');
  assert.equal(report.length, 6, 'doctor line count');
  assert.equal(report[0], `host: ${windows ? 'windows' : 'linux'}/amd64`);
  assert.equal(report[1], `native target: ${nativeTarget}`);
  assert.match(report[2], windows ? /^compiler: msvc$/u : /^compiler: (gcc|clang)$/u);
  assert.match(report[3], /^compiler version: ".+"$/u);
  assert.match(report[4], windows ? /^Windows SDK: \d+\.\d+\.\d+\.\d+$/u : /^libc: glibc \d+\.\d+$/u);
  assert.equal(report[5], '', 'doctor final newline');
  assert.deepEqual(readdirSync(scratch), [], 'inspection wrote files before project creation');
}
assert.match(command('new', exe, ['new', 'hello-fairy', '--uid', 'example.hello-fairy'], scratch), /created Fairy C package/);
const workspace = join(scratch, 'hello-fairy');
const files = ['fairy.toml', 'src/main.fy', 'tests/main.fy', 'README.md'];
if (installed) files.push('.gitignore');
const original = files.map(path => sha(join(workspace, path)));
assert.match(command('check', exe, ['check'], workspace), /lock unlocked\n$/);
assert.ok(!readdirSync(workspace).includes('fairy.lock'), 'check created a lock');
assert.equal(command('lock', exe, ['lock'], workspace), 'lock updated\n');
if (!windows) {
  assert.equal(command('lock-development', exe, ['lock', '--native'], workspace), 'lock updated\n');
  assert.equal(command('lock-release', exe, ['lock', '--native', '--release'], workspace), 'lock updated\n');
}
const lockHash = sha(join(workspace, 'fairy.lock'));
function unchanged() {
  assert.equal(sha(join(workspace, 'fairy.lock')), lockHash, 'locked workflow changed lock');
  assert.deepEqual(files.map(path => sha(join(workspace, path))), original, 'workflow changed starter files');
}
assert.match(command('check-locked', exe, ['check', '--locked'], workspace), /lock verified\n$/);
unchanged();
let testOutput;
for (const [name, args] of [
  ['test', ['test', '--locked']],
  ['native-test', ['test', '--native', '--locked']],
  ['native-test-release', ['test', '--native', '--release', '--locked']],
]) {
  const output = command(name, exe, args, workspace);
  assert.match(output, /1 passed; 0 failed/);
  if (testOutput === undefined) testOutput = output;
  else assert.equal(output, testOutput, 'test modes disagree');
  unchanged();
}
function nativeArgs(commandName, flags) {
  const locked = [commandName, '--locked', ...flags];
  if (!windows) return locked;
  const result = spawnSync(exe, locked, { cwd: workspace, encoding: 'utf8', timeout: 45000, windowsHide: true });
  assert.equal(result.status, 7, 'MSVC must reject a source-only lock');
  assert.equal(result.stdout, '');
  assert.match(result.stderr, /missing supported native lock for x86_64-windows-msvc\//u);
  unchanged();
  return [commandName, ...flags];
}
if (installed) {
  const output = `build/hello-fairy${windows ? '.exe' : ''}`;
  for (const [profile, flags] of [['development', []], ['release', ['--release']]]) {
    assert.equal(command(`build-${profile}`, exe, nativeArgs('build', flags), workspace),
      `built: ${output} (${nativeTarget}, ${profile}, lock ${windows ? 'unlocked' : 'verified'})\n`);
    assert.equal(command(`execute-${profile}`, join(workspace, output), [], workspace), '');
    unchanged();
  }
}
assert.equal(command('run', exe, nativeArgs('run', []), workspace), '');
unchanged();
assert.equal(command('run-release', exe, nativeArgs('run', ['--release']), workspace), '');
unchanged();
assert.equal(sha(exe), executableHash, 'compiler executable changed');
if (lsp) assert.equal(sha(lsp), lspHash, 'LSP executable changed');
const schema = installed ? 'fairyc.local-install-smoke/v1' : `fairyc.local-starter-smoke/${packageLocal ? 'v2' : 'v1'}`;
const receipt = { schema, executable_sha256: executableHash,
  executable_bytes: statSync(exe).size, lock_sha256: lockHash, node: process.version, ...buildIdentity,
  platform: `${process.platform}/${process.arch}`, steps,
  ...(archive ? { preview_candidate_archive: relative(repo, archive), archive_sha256: sha(archive), archive_bytes: statSync(archive).size,
    preview_checksums_sha256: previewChecksumsHash, lsp_sha256: lspHash, lsp_bytes: lspBytes } : {}) };
writeFileSync(join(root, 'receipt.json'), JSON.stringify(receipt, null, 2) + '\n', { flag: 'wx' });
console.log(JSON.stringify({ receipt: relative(repo, join(root, 'receipt.json')), executable_sha256: executableHash }));
