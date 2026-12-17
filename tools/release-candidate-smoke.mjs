import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { closeSync, cpSync, lstatSync, mkdirSync, mkdtempSync, openSync, readFileSync, readdirSync, realpathSync, writeFileSync } from 'node:fs';
import { isAbsolute, join, relative } from 'node:path';
import { pathToFileURL } from 'node:url';
import { parseArgs } from 'node:util';
import { arm64SmokeMode } from './linux-release/arm64-smoke.mjs';
import { installedGoGates, installedSmokeStepNames } from './release-candidate-record.mjs';
import { smokeSchema, verifyPackagedInstall } from './release-downloads.mjs';
import { verifyUpgradeBaseline } from './release-upgrade-baseline.mjs';
import { distributionLinkerFlags } from './release-version.mjs';
import { lspProbeInput, verifyLspProbe } from './windows-preview/lsp-probe.mjs';

const { values } = parseArgs({ options: {
  installed: { type: 'string', multiple: true },
  'release-version': { type: 'string', multiple: true },
  revision: { type: 'string', multiple: true },
  'package-receipt': { type: 'string', multiple: true },
  'upgrade-baseline': { type: 'string', multiple: true },
  target: { type: 'string', multiple: true },
  'physical-host': { type: 'boolean', multiple: true },
  'qemu-sysroot': { type: 'string', multiple: true },
} });
assert.ok(Object.values(values).every(value => value.length === 1), 'expected one value per smoke option');
const installed = values.installed?.[0];
const version = values['release-version']?.[0];
const revision = values.revision?.[0];
const packageReceipt = values['package-receipt']?.[0];
const upgradeBaseline = values['upgrade-baseline']?.[0];
const targetID = values.target?.[0];
const qemuSysroot = values['qemu-sysroot']?.[0];
assert.ok(installed && isAbsolute(installed) && version && /^[0-9a-f]{40}$/u.test(revision),
  'usage: node tools/release-candidate-smoke.mjs --installed <absolute-extracted-directory> --release-version <tag> --revision <full-commit> [--package-receipt <receipt.json>] (--upgrade-baseline <absolute-v0.39.0-or-v0.31.0-directory> | --target <opt-in-target-id> [--qemu-sysroot <absolute-directory> | --physical-host])');
distributionLinkerFlags(version);
const windows = process.platform === 'win32';
assert.ok(windows || process.platform === 'linux', 'requires Windows or Linux');
const arm64 = arm64SmokeMode({ target: targetID, platform: process.platform, arch: process.arch, sysroot: qemuSysroot,
  physicalHost: values['physical-host']?.[0] });
const repo = realpathSync(join(import.meta.dirname, '..'));
assert.equal(realpathSync(process.cwd()), repo, 'run from compiler repository');
const policy = spawnSync('go', ['run', '-mod=readonly', './tools/dev/fairyc-release-target',
  ...(targetID === undefined ? [] : [targetID])], {
  cwd: repo, encoding: 'utf8', timeout: 180_000, windowsHide: true,
});
if (policy.error) throw policy.error;
assert.equal(policy.status, 0, policy.stderr);
const releaseTarget = JSON.parse(policy.stdout);
assert.equal(releaseTarget.host.os, windows ? 'windows' : 'linux');
assert.equal(releaseTarget.host.arch, arm64 ? 'arm64' : process.arch === 'x64' ? 'amd64' : process.arch,
  'installed target differs from the expected host or emulated architecture');
assert.equal(releaseTarget.optIn, targetID !== undefined, 'explicit smoke targets must be opt-in previews');
if (releaseTarget.optIn) assert.ok(packageReceipt, 'preview smoke requires --package-receipt');
const platform = arm64?.platform ?? process.platform + '/' + process.arch;
const baseline = releaseTarget.optIn ? undefined : await verifyUpgradeBaseline(upgradeBaseline, platform);
assert.ok(!releaseTarget.optIn || upgradeBaseline === undefined, 'AMD64 upgrade baseline does not apply to the preview target');
const install = realpathSync(installed);
const extension = windows ? '.exe' : '';
const compiler = 'fairyc' + extension;
const server = 'fairyc-lsp' + extension;
const cmake = process.env.FAIRYC_CMAKE || 'cmake';
const manifest = 'SHA256SUMS.txt';
const files = [compiler, server, 'README.txt', 'LICENSE', 'LICENSING.md', 'THIRD_PARTY_NOTICES.md', 'GO-LICENSE.txt'];
assert.deepEqual(readdirSync(install).sort(), [...files, manifest].sort(), 'unexpected installation contents');
const hashes = new Map();
assert.ok(lstatSync(join(install, manifest)).isFile(), 'expected a regular checksum manifest');
assert.ok(lstatSync(join(install, manifest)).size <= 4096, 'oversized checksum manifest');
const manifestBytes = readFileSync(join(install, manifest));
for (const line of manifestBytes.toString('utf8').trimEnd().split(/\r?\n/u)) {
  const match = /^([0-9a-f]{64})  ([A-Za-z0-9_.-]+)$/u.exec(line);
  assert.ok(match && files.includes(match[2]) && !hashes.has(match[2]), 'invalid or duplicate installed checksum');
  const path = join(install, match[2]);
  assert.ok(lstatSync(path).isFile(), match[2] + ' must be a regular file');
  const actual = createHash('sha256').update(readFileSync(path)).digest('hex');
  assert.equal(actual, match[1], match[2] + ' checksum differs');
  hashes.set(match[2], actual);
}
assert.equal(hashes.size, files.length, 'missing installed checksum');
if (baseline) assert.notEqual(hashes.get(compiler), baseline.evidence.compiler_sha256, 'baseline and candidate compilers are identical');
const archive = packageReceipt === undefined ? undefined : await verifyPackagedInstall(realpathSync(packageReceipt), {
  platform, version, revision, checksumsSHA256: createHash('sha256').update(manifestBytes).digest('hex'),
});
if (archive) console.log('PASS packaged archive and sidecar');

const cache = join(repo, '.cache');
mkdirSync(cache, { recursive: true });
const root = mkdtempSync(join(cache, 'release-candidate-smoke-'));
console.log('Validation logs: ' + relative(repo, root));
const steps = [];
const exe = join(install, compiler);
const lsp = join(install, server);
const env = { ...process.env, FAIRYC_RELEASE_COMPILER: exe, FAIRYC_CMAKE: cmake, CGO_ENABLED: '0' };
let guestEnv;
if (arm64?.emulated) {
  const sysroot = realpathSync(qemuSysroot);
  assert.ok(lstatSync(realpathSync(join(sysroot, 'lib', 'ld-linux-aarch64.so.1'))).isFile(), 'ARM64 sysroot loader is missing');
  const aliases = join(root, 'cross-tools');
  mkdirSync(aliases);
  for (const name of ['gcc', 'ar']) {
    writeFileSync(join(aliases, name), `#!/bin/sh\nexec aarch64-linux-gnu-${name} "$@"\n`, { flag: 'wx', mode: 0o755 });
  }
  env.FAIRYC_ARM64_QEMU_SYSROOT = sysroot;
  env.FAIRYC_ARM64_QEMU_TOOL_DIR = aliases;
  guestEnv = { ...env, PATH: aliases + ':' + env.PATH };
}
if (baseline) {
  env.FAIRYC_UPGRADE_BASELINE_COMPILER = baseline.compiler;
  env.FAIRYC_CABI_BASELINE_COMPILER = baseline.compiler;
}
function run(name, binary, args, { cwd = repo, input = '', timeout = 60_000, commandEnv = env } = {}) {
  const start = Date.now();
  const result = spawnSync(binary, args, {
    cwd, env: commandEnv, input, timeout, encoding: 'utf8', windowsHide: true, maxBuffer: 4 * 1024 * 1024,
  });
  const log = name + '.log';
  writeFileSync(join(root, log), (result.stdout ?? '') + (result.stderr ?? ''), { flag: 'wx' });
  if (result.error) throw result.error;
  assert.equal(result.status, 0, `${name} failed. See ${join(root, log)}`);
  steps.push({ name, elapsed_ms: Date.now() - start, log });
  console.log('PASS ' + name);
  return result.stdout;
}

function runInstalled(name, binary, args, options) {
  if (!arm64?.emulated) return run(name, binary, args, options);
  return run(name, 'qemu-aarch64', ['-L', env.FAIRYC_ARM64_QEMU_SYSROOT, binary, ...args],
    { ...options, commandEnv: guestEnv });
}

function goGate(name, packagePath, test) {
  const log = name + '.jsonl';
  const path = join(root, log);
  const start = Date.now();
  console.log('RUN ' + name);
  const fd = openSync(path, 'wx');
  let result;
  try {
    result = spawnSync('go', [
      'test', '-mod=readonly', '-count=1', '-timeout', '4m', '-json', packagePath, '-run', '^' + test + '$',
    ], { cwd: repo, env, stdio: ['ignore', fd, fd], timeout: 300_000, windowsHide: true });
  } finally {
    closeSync(fd);
  }
  if (result.error) throw new Error(`${name}: ${result.error.message}. See ${path}`, { cause: result.error });
  assert.equal(result.status, 0, `${name} failed. See ${path}`);
  const passed = readFileSync(path, 'utf8').split(/\r?\n/u).some(line => {
    if (!line.startsWith('{')) return false;
    const event = JSON.parse(line);
    return event.Action === 'pass' && event.Package?.endsWith(packagePath.slice(1)) && event.Test === test;
  });
  assert.ok(passed, `${name}: required test did not pass: ${test}. See ${path}`);
  steps.push({ name, elapsed_ms: Date.now() - start, log });
  console.log('PASS ' + name);
}

assert.equal(run('source-revision', 'git', ['rev-parse', 'HEAD']).trim(), revision);
run('cli-preflight', process.execPath, ['tools/release-preflight.mjs'], { timeout: 660_000 });
const identity = runInstalled('compiler-identity', exe, ['--version']);
assert.ok(identity.endsWith(`revision: ${revision}\nmodified: false\n`), 'candidate source revision or cleanliness differs');
assert.equal(runInstalled('compiler-release', exe, ['--release-version']), version + '\n');
assert.equal(runInstalled('lsp-release', lsp, ['--release-version']), version + '\n');
const doctor = runInstalled('doctor', exe, releaseTarget.optIn ? ['experimental', 'doctor-target', releaseTarget.id] : ['doctor']);
assert.ok(doctor.split('\n').includes(`native target: ${releaseTarget.id}`), 'installed target differs from release policy');
verifyLspProbe(runInstalled('lsp-protocol', lsp, [], { cwd: root, input: lspProbeInput(pathToFileURL(root).href) }));
let packetLedger;
if (releaseTarget.optIn) {
  goGate('arm64-app-and-c-consumer', './internal/cli', 'TestReleaseInstalledLinuxARM64Preview');
  goGate('arm64-cmake-consumers', './internal/cli', 'TestReleaseInstalledLinuxARM64PreviewCMakeConsumers');
} else {
  run('installed-starter', process.execPath, ['tools/starter-smoke.mjs', '--installed', exe], { timeout: 240_000 });
  for (const [name, packagePath, test] of installedGoGates) {
    goGate(name, packagePath, test);
  }
  const packet = join(root, 'packet-ledger');
  mkdirSync(packet);
  for (const name of ['fairy.toml', 'fairy.lock', 'src']) {
    cpSync(join(repo, 'examples', 'packet_ledger', name), join(packet, name), { recursive: true });
  }
  if (!windows) {
    // Only the temporary copy may acquire host-specific profiles.
    const lock = join(packet, 'fairy.lock');
    const source = readFileSync(lock);
    const prepared = spawnSync(exe, ['prepare', '--all', '--json'], {
      cwd: packet, env, encoding: 'utf8', timeout: 180_000,
    });
    if (prepared.error) throw prepared.error;
    assert.equal(prepared.status, 0, prepared.stderr);
    const report = JSON.parse(prepared.stdout);
    assert.equal(report.source, 'matched');
    assert.equal(report.native.length, 4);
    const doctor = spawnSync(exe, ['doctor', '--workspace', '--json'], {
      cwd: packet, env, encoding: 'utf8', timeout: 60_000,
    });
    if (doctor.error) throw doctor.error;
    assert.equal(doctor.status, 0, doctor.stderr);
    const health = JSON.parse(doctor.stdout);
    assert.equal(health.lock, 'matched');
    assert.equal(health.sourceSha256, createHash('sha256').update(source).digest('hex'));
  }
  const corpus = run('packet-ledger', 'go', ['run', '-mod=readonly', './examples/packet_ledger/verify', '--project', packet, '--full', '--fairyc', exe], {
    timeout: 480_000,
  });
  packetLedger = corpus.split(/\r?\n/u).filter(line => /^(development|release): /u.test(line));
  assert.equal(packetLedger.length, 4, 'expected full corpus and fragmented input results for both profiles');
  for (const line of packetLedger) console.log(line);
  assert.deepEqual(steps.map(step => step.name), installedSmokeStepNames);
}
const receipt = {
  schema: arm64?.schema ?? smokeSchema,
  release_version: version,
  revision,
  platform,
  ...(releaseTarget.optIn && { target: releaseTarget.id }),
  ...(arm64 && { host: arm64.host, execution: arm64.emulated ? 'qemu-user' : 'native',
    physical_validation: arm64.physicalValidation, coverage: arm64.coverage }),
  ...(baseline && { upgrade_baseline: baseline.evidence }),
  ...(archive && { archive }),
  doctor: doctor.trimEnd(),
  files_sha256: Object.fromEntries(hashes),
  ...(packetLedger && { packet_ledger: packetLedger }),
  steps,
};
const receiptPath = join(root, 'receipt.json');
writeFileSync(receiptPath, JSON.stringify(receipt, null, 2) + '\n', { flag: 'wx' });
console.log(JSON.stringify({ receipt: relative(repo, receiptPath), version, revision }));
