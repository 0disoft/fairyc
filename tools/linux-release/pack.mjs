import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import {
  chmodSync, copyFileSync, lstatSync, mkdirSync, mkdtempSync, readFileSync,
  readdirSync, realpathSync, writeFileSync,
} from 'node:fs';
import { join, relative, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { distributionLinkerFlags } from '../release-version.mjs';
import { lspProbeInput, verifyLspProbe } from '../windows-preview/lsp-probe.mjs';

const args = process.argv.slice(2);
assert.ok(args.length === 0 || (args.length === 2 && args[0] === '--release-version'),
  'usage: node tools/linux-release/pack.mjs [--release-version <tag>]');
const releaseVersion = args[1];
const buildFlags = ['-mod=readonly', '-trimpath', distributionLinkerFlags(releaseVersion)];
assert.equal(process.platform, 'linux', 'requires Linux');
assert.equal(process.arch, 'x64', 'requires AMD64');
const repo = realpathSync(resolve(import.meta.dirname, '../..'));
assert.equal(realpathSync(process.cwd()), repo, 'run from compiler repository');
const env = { ...process.env, LC_ALL: 'C', TAR_OPTIONS: '',
  CGO_ENABLED: '0', GOOS: 'linux', GOARCH: 'amd64', GOAMD64: 'v1' };

function command(binary, args, cwd = repo, input = '') {
  const result = spawnSync(binary, args, {
    cwd, env, shell: false, input, encoding: 'utf8', timeout: 180_000, maxBuffer: 1024 * 1024,
  });
  if (result.error) throw result.error;
  assert.equal(result.status, 0, [binary, ...args, result.stderr, result.stdout].join(' '));
  assert.equal(result.stderr, '', binary + ' stderr');
  return result.stdout;
}

const sha = path => createHash('sha256').update(readFileSync(path)).digest('hex');
const git = (...args) => command('git', args).trim();
const revision = git('rev-parse', 'HEAD');
assert.match(revision, /^[0-9a-f]{40}$/u);
assert.equal(git('status', '--porcelain'), '', 'package a clean commit');
const goVersion = command('go', ['env', 'GOVERSION']).trim();
const goRoot = command('go', ['env', 'GOROOT']).trim();
const notice = readFileSync(join(repo, 'THIRD_PARTY_NOTICES.md'), 'utf8');
assert.ok(notice.includes('Toolchain inspected: Go ' + goVersion.slice(2) + ' (Linux AMD64, CGO disabled)'),
  'Go notice does not match the Linux build toolchain');
assert.equal(sha(join(goRoot, 'LICENSE')), sha(join(repo, 'GO-LICENSE.txt')),
  'bundled Go license differs from the build toolchain');

const cache = join(repo, '.cache');
mkdirSync(cache, { recursive: true });
const root = mkdtempSync(join(cache, 'linux-release-'));
const stage = join(root, 'stage');
const extracted = join(root, 'extracted');
const scratch = join(root, 'scratch');
for (const directory of [stage, extracted, scratch]) mkdirSync(directory);

const executables = ['fairyc', 'fairyc-lsp'];
for (const name of executables) {
  const binary = join(stage, name);
  command('go', ['build', ...buildFlags, '-o', binary, './cmd/' + name]);
  const metadata = command('go', ['version', '-m', binary]).split('\n');
  assert.ok(metadata[0].endsWith(': ' + goVersion), name + ' Go version differs');
  for (const identity of [
    '\tpath\tgithub.com/0disoft/fairyc/cmd/' + name,
    '\tbuild\tCGO_ENABLED=0', '\tbuild\tGOOS=linux', '\tbuild\tGOARCH=amd64',
    '\tbuild\tGOAMD64=v1', '\tbuild\tvcs.revision=' + revision, '\tbuild\tvcs.modified=false',
  ]) {
    assert.ok(metadata.includes(identity), name + ' build metadata missing ' + identity.trim());
  }
  chmodSync(binary, 0o755);
}

const notices = ['LICENSE', 'LICENSING.md', 'THIRD_PARTY_NOTICES.md', 'GO-LICENSE.txt'];
copyFileSync(join(repo, 'docs', 'ops', 'linux-candidate-README.txt'), join(stage, 'README.txt'));
for (const name of notices) copyFileSync(join(repo, name), join(stage, name));
for (const name of ['README.txt', ...notices]) chmodSync(join(stage, name), 0o644);
const files = [...executables, 'README.txt', ...notices];
const hashes = Object.fromEntries(files.map(name => [name, sha(join(stage, name))]));
const manifest = 'SHA256SUMS.txt';
writeFileSync(join(stage, manifest), files.map(name => hashes[name] + '  ' + name).join('\n') + '\n',
  { flag: 'wx', mode: 0o644 });
chmodSync(join(stage, manifest), 0o644);
const entries = [...files, manifest];

const archiveName = 'fairyc-linux-amd64-candidate.tar.gz';
const archive = join(root, archiveName);
command('tar', ['--create', '--gzip', '--file', archive, '--format=ustar', '--mtime=@0',
  '--owner=0', '--group=0', '--numeric-owner', '--directory', stage, ...entries]);
const archiveHash = sha(archive);
assert.deepEqual(command('tar', ['--list', '--gzip', '--file', archive]).trimEnd().split('\n').sort(), entries.toSorted());
command('tar', ['--extract', '--gzip', '--file', archive, '--directory', extracted,
  '--no-same-owner', '--no-same-permissions']);
assert.deepEqual(readdirSync(extracted).sort(), entries.toSorted());
for (const name of entries) {
  const path = join(extracted, name);
  assert.ok(lstatSync(path).isFile(), 'expected a regular file: ' + name);
  assert.equal(sha(path), name === manifest ? sha(join(stage, name)) : hashes[name]);
}
assert.equal(sha(archive), archiveHash, 'archive changed during verification');
const checksum = archive + '.sha256';
writeFileSync(checksum, archiveHash + '  ' + archiveName + '\n', { flag: 'wx' });

const compiler = join(extracted, 'fairyc');
const version = command(compiler, ['--version'], scratch);
assert.ok(version.endsWith('revision: ' + revision + '\nmodified: false\n'));
const lsp = join(extracted, 'fairyc-lsp');
assert.match(command(lsp, ['--version'], scratch), /^fairyc-lsp \d+\.\d+\.\d+\n$/u);
verifyLspProbe(command(lsp, [], scratch, lspProbeInput(pathToFileURL(scratch).href)));
if (releaseVersion !== undefined) {
  for (const binary of [compiler, lsp]) {
    assert.equal(command(binary, ['--release-version'], scratch), `${releaseVersion}\n`);
  }
}
assert.equal(git('rev-parse', 'HEAD'), revision, 'source revision changed during packaging');
assert.equal(git('status', '--porcelain'), '', 'checkout changed during packaging');

const receipt = {
  schema: 'fairyc.local-linux-release-candidate/v1',
  platform: 'linux/amd64', revision, go_version: goVersion, build_flags: buildFlags,
  release_version: releaseVersion,
  archive: relative(repo, archive), archive_sha256: archiveHash, archive_bytes: lstatSync(archive).size,
  checksum: relative(repo, checksum), checksums_sha256: sha(join(extracted, manifest)),
  files_sha256: hashes, compiler: relative(repo, compiler), lsp_protocol: 'passed',
};
const receiptPath = join(root, 'receipt.json');
writeFileSync(receiptPath, JSON.stringify(receipt, null, 2) + '\n', { flag: 'wx' });
console.log(JSON.stringify({ receipt: relative(repo, receiptPath), archive_sha256: archiveHash }));
