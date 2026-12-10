import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import {
  chmodSync, copyFileSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { parseArgs } from 'node:util';

import { distributionLinkerFlags } from '../release-version.mjs';
import { lspProbeInput, verifyLspProbe } from '../windows-preview/lsp-probe.mjs';

const repo = realpathSync(resolve(import.meta.dirname, '../..'));
const target = 'aarch64-apple-darwin';
const binaries = ['fairyc', 'fairyc-lsp'];
const notices = ['LICENSE', 'LICENSING.md', 'THIRD_PARTY_NOTICES.md', 'GO-LICENSE.txt'];
const payload = [...binaries, 'README.txt', ...notices];
const manifest = 'SHA256SUMS.txt';
const entries = [...payload, manifest];
const archiveName = 'fairyc-darwin-arm64-preview-candidate.tar.gz';
const hash = data => createHash('sha256').update(data).digest('hex');
const hashFile = file => hash(readFileSync(file));
const checksumLine = (name, digest) => digest + '  ' + name + '\n';

function run(binary, args, { cwd = repo, env = process.env, input, status = 0, stderr, timeout = 60_000 } = {}) {
  const result = spawnSync(binary, args, { cwd, env, input, timeout, maxBuffer: 64 * 1024 * 1024, windowsHide: true });
  if (result.error) throw result.error;
  assert.equal(result.status, status, [basename(binary), ...args].join(' ') + ': ' + result.stderr.toString('utf8'));
  if (stderr !== undefined) assert.match(result.stderr.toString('utf8'), stderr);
  return result.stdout;
}

function text(binary, args, options) {
  return run(binary, args, options).toString('utf8').replaceAll('\r\n', '\n');
}

function verifyArchive(archive, checksum, install) {
  const digest = hashFile(archive);
  assert.equal(readFileSync(checksum, 'utf8'), checksumLine(basename(archive), digest), 'archive checksum differs');
  const contents = text('tar', ['-tzf', archive]).trimEnd().split('\n');
  assert.deepEqual(contents.toSorted(), entries.toSorted(), 'archive members differ');
  const modes = text('tar', ['-tvzf', archive]).trimEnd().split('\n').map(line => line.slice(0, 10));
  assert.equal(modes.length, contents.length, 'archive member modes differ');
  for (const name of binaries) assert.equal(modes[contents.indexOf(name)], '-rwxr-xr-x', name + ' requires executable mode 0755');
  const sums = text('tar', ['-xOzf', archive, manifest]);
  let expected = '';
  for (const name of payload) {
    // Read by name to stdout, then write fixed local names. Tar never creates paths.
    const data = run('tar', ['-xOzf', archive, name]);
    expected += checksumLine(name, hash(data));
    if (binaries.includes(name)) {
      assert.ok(data.length >= 32 && data.readUInt32LE(0) === 0xfeedfacf &&
        data.readUInt32LE(4) === 0x0100000c && data.readUInt32LE(8) === 0 &&
        data.readUInt32LE(12) === 2, name + ' requires a thin ARM64 Mach-O executable');
    }
    if (install !== undefined) writeFileSync(join(install, name), data, { flag: 'wx', mode: binaries.includes(name) ? 0o755 : 0o644 });
  }
  assert.equal(sums, expected, 'installed file checksums differ');
  assert.equal(hashFile(archive), digest, 'archive changed during verification');
  return digest;
}

function pack(version) {
  assert.ok(process.platform === 'linux' || process.platform === 'darwin',
    'package on macOS or Linux (including WSL) to retain executable modes');
  assert.equal(realpathSync(process.cwd()), repo, 'run packaging from the compiler repository');
  const revision = text('git', ['rev-parse', 'HEAD']).trim();
  assert.match(revision, /^[0-9a-f]{40}$/u);
  assert.equal(text('git', ['status', '--porcelain']), '', 'package a clean commit');
  const go = text('go', ['env', 'GOVERSION']).trim();
  const goroot = text('go', ['env', 'GOROOT']).trim();
  assert.equal(hashFile(join(goroot, 'LICENSE')), hashFile(join(repo, 'GO-LICENSE.txt')), 'Go license differs');
  const buildFlags = ['-mod=readonly', '-trimpath', distributionLinkerFlags(version)];
  mkdirSync(join(repo, '.cache'), { recursive: true });
  const root = mkdtempSync(join(repo, '.cache', 'apple-silicon-preview-'));
  const stage = join(root, 'stage');
  mkdirSync(stage);
  try {
    const env = { ...process.env, GOOS: 'darwin', GOARCH: 'arm64', GOARM64: 'v8.0', CGO_ENABLED: '0' };
    for (const name of binaries) {
      const file = join(stage, name);
      run('go', ['build', ...buildFlags, '-o', file, './cmd/' + name], { env, timeout: 600_000 });
      const metadata = text('go', ['version', '-m', file]).split('\n');
      for (const value of [
        '\tpath\tgithub.com/0disoft/fairyc/cmd/' + name, '\tbuild\tGOOS=darwin', '\tbuild\tGOARCH=arm64',
        '\tbuild\tGOARM64=v8.0', '\tbuild\tCGO_ENABLED=0', '\tbuild\tvcs.revision=' + revision, '\tbuild\tvcs.modified=false',
      ]) assert.ok(metadata.includes(value), name + ' build metadata missing ' + value.trim());
      assert.ok(metadata[0].endsWith(': ' + go), name + ' Go version differs');
      chmodSync(file, 0o755);
    }
    for (const name of notices) copyFileSync(join(repo, name), join(stage, name));
    copyFileSync(join(repo, 'docs', 'ops', 'apple-silicon-preview-README.txt'), join(stage, 'README.txt'));
    writeFileSync(join(stage, manifest), payload.map(name => checksumLine(name, hashFile(join(stage, name)))).join(''));
    const archive = join(root, archiveName);
    const checksum = archive + '.sha256';
    run('tar', ['--format', 'ustar', '-czf', archive, '-C', stage, ...entries]);
    writeFileSync(checksum, checksumLine(archiveName, hashFile(archive)));
    const digest = verifyArchive(archive, checksum);
    assert.equal(text('git', ['rev-parse', 'HEAD']).trim(), revision, 'source revision changed during packaging');
    assert.equal(text('git', ['status', '--porcelain']), '', 'checkout changed during packaging');
    console.log(JSON.stringify({ platform: 'darwin/arm64', target, revision, go, version, archive, checksum, sha256: digest }));
  } catch (error) {
    rmSync(root, { recursive: true, force: true });
    throw error;
  }
  rmSync(stage, { recursive: true });
}

function smoke(archive, checksum, version) {
  assert.ok(process.platform === 'darwin' && process.arch === 'arm64', 'installed smoke requires native darwin/arm64');
  const scratch = mkdtempSync(join(tmpdir(), 'fairyc-apple-silicon-smoke-'));
  try {
    const install = join(scratch, 'install');
    const project = join(scratch, 'project');
    mkdirSync(install);
    mkdirSync(join(project, 'src'), { recursive: true });
    const digest = verifyArchive(archive, checksum, install);
    const compiler = join(install, 'fairyc');
    const lsp = join(install, 'fairyc-lsp');
    const cwd = project;
    const fairyc = (...args) => text(compiler, args, { cwd });
    const identity = fairyc('--version');
    const revision = /^revision: ([a-f0-9]{40})$/mu.exec(identity)?.[1];
    assert.ok(revision && /^modified: false$/mu.test(identity), 'expected a clean compiler revision');
    for (const binary of [compiler, lsp]) assert.equal(text(binary, ['--release-version'], { cwd }), version + '\n');
    verifyLspProbe(run(lsp, [], { cwd, input: lspProbeInput(pathToFileURL(project).href) }));
    assert.match(fairyc('experimental', 'doctor-target', target), /compiler version: "Apple clang version /u);
    writeFileSync(join(project, 'fairy.toml'), [
      'schema = "fairyc.manifest/v1"', '[package]', 'uid = "preview.apple-silicon"', 'name = "apple-silicon"',
      'version = "1.0.0"', 'language = "fairyc-language/20"', 'source = "src"', '',
    ].join('\n'));
    const sourcePath = join(project, 'src', 'main.fy');
    const source = [
      'module main;', '@repr(C) struct Pair { i64 left; i64 right; }',
      'fn Pair identity(Pair value) { return value; }',
      'fn i32 scalar(i32 value) { return value; }',
      'fn i32 main() { return scalar(129); }', '',
    ].join('\n');
    writeFileSync(sourcePath, source);
    fairyc('check');
    const lockPath = join(project, 'fairy.lock');
    const lockHash = hashFile(lockPath);
    fairyc('check', '--locked');
    const native = ['--target', target, '--cc', 'clang', '--locked'];
    for (const [profile, label] of [['low', 'development'], ['optimized', 'release']]) {
      const artifact = 'build/app-' + profile;
      const mode = [...native, '--profile', profile];
      const result = JSON.parse(fairyc('experimental', 'build-workspace', ...mode, '--output', artifact, '--json'));
      assert.equal(result.target, target);
      assert.equal(result.profile, label);
      assert.equal(result.lockSha256, lockHash);
      assert.equal(result.artifact.sha256, hashFile(join(project, artifact)));
      run(join(project, artifact), [], { cwd, status: 129 });
      assert.match(fairyc('experimental', 'run-workspace', ...mode), /^native workspace status: 129 /u);
    }
    const bundle = 'build/apple.zip';
    fairyc('experimental', 'build-lib', ...native, '--release', '--abi-records', '--output', bundle,
      '--export', 'main::scalar=fairy_scalar', '--export', 'main::identity=fairy_identity');
    fairyc('verify-library', bundle);
    const header = 'fairyc_exports.h';
    const library = 'libfairyc_exports.a';
    const abi = JSON.parse(text('/usr/bin/unzip', ['-p', bundle, 'fairyc_abi.json'], { cwd }));
    assert.equal(abi.target, target);
    assert.equal(abi.records[0].sizeBytes, 16);
    const tag = abi.records[0].tag;
    assert.match(tag, /^[a-zA-Z_]\w*$/u);
    for (const member of [header, library]) {
      writeFileSync(join(project, 'build', member), run('/usr/bin/unzip', ['-p', bundle, member], { cwd }), { flag: 'wx' });
    }
    writeFileSync(join(project, 'build', 'consumer.c'), [
      '#include "fairyc_exports.h"', 'int main(void) {', '    struct ' + tag + ' pair = {19, 23};',
      '    struct ' + tag + ' result = fairy_identity(pair);',
      '    return fairy_scalar(42) == 42 && result.left == 19 && result.right == 23 ? 0 : 1;', '}', '',
    ].join('\n'));
    run('/usr/bin/xcrun', ['--sdk', 'macosx', 'clang', '-target', 'arm64-apple-macos14.0', '-std=c11',
      '-Wall', '-Wextra', '-Werror', 'build/consumer.c', 'build/' + library, '-o', 'build/consumer'], { cwd });
    run(join(project, 'build', 'consumer'), [], { cwd });
    assert.equal(hashFile(lockPath), lockHash);
    writeFileSync(sourcePath, 'module main; fn i32 main() { assert(false); return 0; }\n');
    fairyc('check');
    run(compiler, ['experimental', 'run-workspace', ...native, '--profile', 'low'], {
      cwd, status: 5, stderr: /assertion-failed/u,
    });
    console.log(JSON.stringify({ platform: 'darwin/arm64', target, revision, version, sha256: digest, nativeSmoke: 'passed' }));
  } finally {
    rmSync(scratch, { recursive: true, force: true });
  }
}

const [mode, ...args] = process.argv.slice(2);
const { values } = parseArgs({ args, options: {
  version: { type: 'string' }, archive: { type: 'string' }, checksum: { type: 'string' },
} });
if (mode === 'pack') {
  assert.ok(values.version && !values.archive && !values.checksum, 'pack --version <tag>');
  pack(values.version);
} else if (mode === 'verify' || mode === 'smoke') {
  assert.ok(values.archive && values.checksum, mode + ' requires --archive and --checksum');
  const archive = resolve(values.archive);
  const checksum = resolve(values.checksum);
  if (mode === 'verify') {
    assert.equal(values.version, undefined, 'verify only inspects the archive');
    console.log(JSON.stringify({ sha256: verifyArchive(archive, checksum), nativeSmoke: 'not-run' }));
  } else {
    assert.ok(values.version, 'smoke requires --version <tag>');
    smoke(archive, checksum, values.version);
  }
} else {
  throw new Error('expected pack, verify or smoke');
}
