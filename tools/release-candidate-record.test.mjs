import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createCandidateRecord, installedSmokeStepNames, verifyCandidateArchives } from './release-candidate-record.mjs';

const revision = 'a'.repeat(40);
const version = 'v0.30.0';
const sha256 = bytes => createHash('sha256').update(bytes).digest('hex');

function fixture(t) {
  const root = mkdtempSync(join(tmpdir(), 'fairyc-release-candidate-'));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const transfer = join(root, 'transfer');
  mkdirSync(transfer);

  function platformEvidence(platform, archiveName, windows) {
    const packageDirectory = join(root, windows ? 'windows-package' : 'linux-package');
    const smokeDirectory = join(root, windows ? 'windows-smoke' : 'linux-smoke');
    mkdirSync(packageDirectory);
    mkdirSync(smokeDirectory);
    const packagePath = join(packageDirectory, 'receipt.json');
    const smokePath = join(smokeDirectory, 'receipt.json');
    const identityPath = join(smokeDirectory, 'compiler-identity.log');
    const extension = windows ? '.exe' : '';
    const files = ['README.txt', 'fairyc' + extension, 'fairyc-lsp' + extension,
      'LICENSE', 'LICENSING.md', 'THIRD_PARTY_NOTICES.md', 'GO-LICENSE.txt'];
    const hashes = Object.fromEntries(files.map(name => [name, sha256(platform + name)]));
    const checksums = sha256(files.map(name => `${hashes[name]}  ${name}\n`).join(''));
    const bytes = Buffer.from('archive ' + platform);
    const digest = sha256(bytes);
    const sidecar = `${digest}  ${archiveName}\n`;
    const archive = join(packageDirectory, archiveName);
    writeFileSync(archive, bytes);
    writeFileSync(archive + '.sha256', sidecar);
    copyFileSync(archive, join(transfer, archiveName));
    copyFileSync(archive + '.sha256', join(transfer, archiveName + '.sha256'));

    const packaging = windows
      ? { schema: 'fairyc.local-starter-smoke/v2', platform, vcs_revision: revision, preview_checksums_sha256: checksums }
      : { schema: 'fairyc.local-linux-release-candidate/v1', platform: 'linux/amd64', revision, checksums_sha256: checksums };
    Object.assign(packaging, { release_version: version, go_version: 'go1.27.1', archive_sha256: digest, archive_bytes: bytes.length });
    const smoke = { schema: 'fairyc.release-candidate-smoke/v1', release_version: version, revision, platform,
      archive: { name: archiveName, sha256: digest }, files_sha256: hashes,
      steps: installedSmokeStepNames.map(name => ({ name })) };
    const identity = ['Fairy C Stage 0', 'compiler: (devel)', 'sdk: fairyc-sdk-stdlib/0 0.0.0-stage0.88',
      'language: fairyc-language/20', 'runtime: fairyc-runtime/0', 'revision: ' + revision, 'modified: false', '']
      .join(windows ? '\r\n' : '\n');
    function writeReceipts() {
      writeFileSync(packagePath, JSON.stringify(packaging));
      writeFileSync(smokePath, JSON.stringify(smoke));
    }
    writeReceipts();
    writeFileSync(identityPath, identity);
    return { packagePath, smokePath, identityPath, identity, archive, packaging, smoke, writeReceipts };
  }

  const linux = platformEvidence('linux/x64', 'fairyc-linux-amd64-candidate.tar.gz', false);
  const windows = platformEvidence('win32/x64', 'fairyc-windows-amd64-preview-candidate.zip', true);
  return { root, transfer, linux, windows, args: [linux.packagePath, linux.smokePath, windows.packagePath, windows.smokePath] };
}

test('combines installed and packaged evidence into a transferable candidate record', async t => {
  const { args, transfer, linux, windows } = fixture(t);
  const record = await createCandidateRecord(...args);
  assert.equal(record.schema, 'fairyc.release-candidate/v1');
  assert.equal(record.revision, revision);
  assert.equal(record.version, version);
  assert.equal(record.go_version, 'go1.27.1');
  assert.deepEqual(record.sdk, { identity: 'fairyc-sdk-stdlib/0', version: '0.0.0-stage0.88',
    language_revision: 'fairyc-language/20', runtime_abi: 'fairyc-runtime/0' });
  for (const { packaging, smoke, packagePath, identity, smokePath } of [linux, windows]) {
    const platform = record.platforms[smoke.platform];
    assert.deepEqual(platform.archive, { ...smoke.archive, bytes: packaging.archive_bytes });
    assert.deepEqual(platform.installed.steps, installedSmokeStepNames);
    assert.deepEqual(platform.evidence_sha256, { packaging: sha256(readFileSync(packagePath)),
      smoke: sha256(readFileSync(smokePath)), compiler_identity: sha256(identity) });
  }
  await verifyCandidateArchives(record, transfer);
  const movedArchive = join(transfer, linux.smoke.archive.name);
  writeFileSync(movedArchive, Buffer.alloc(record.platforms['linux/x64'].archive.bytes));
  await assert.rejects(verifyCandidateArchives(record, transfer), /archive SHA-256 differs/u);
});

test('rejects mixed candidates, missing checks and mismatched installation evidence', async t => {
  const { args, linux, windows } = fixture(t);
  windows.smoke.revision = 'b'.repeat(40);
  windows.writeReceipts();
  await assert.rejects(createCandidateRecord(...args), /revisions differ/u);
  windows.smoke.revision = revision;
  windows.smoke.steps.pop();
  windows.writeReceipts();
  await assert.rejects(createCandidateRecord(...args), /incomplete installed smoke steps/u);
  windows.smoke.steps.push({ name: installedSmokeStepNames.at(-1) });
  windows.smoke.files_sha256['fairyc.exe'] = '0'.repeat(64);
  windows.writeReceipts();
  await assert.rejects(createCandidateRecord(...args), /installed checksum manifest differs/u);
  windows.smoke.files_sha256['fairyc.exe'] = sha256(windows.smoke.platform + 'fairyc.exe');
  windows.writeReceipts();
  writeFileSync(windows.identityPath, windows.identity.replace('stage0.88', 'stage0.87'));
  await assert.rejects(createCandidateRecord(...args), /installed SDK identities differ/u);
  writeFileSync(windows.identityPath, windows.identity);
  windows.packaging.go_version = 'go1.27.2';
  windows.writeReceipts();
  await assert.rejects(createCandidateRecord(...args), /packaging Go versions differ/u);
  windows.packaging.go_version = 'go1.27.1';
  windows.writeReceipts();
  linux.smoke.archive.sha256 = '0'.repeat(64);
  linux.writeReceipts();
  await assert.rejects(createCandidateRecord(...args), /packaged and installed archive differ/u);
});

test('candidate CLI validates the transfer and preserves an existing output file', t => {
  const { root, args, transfer } = fixture(t);
  const script = fileURLToPath(new URL('./release-candidate-record.mjs', import.meta.url));
  const output = join(root, 'candidate.json');
  const run = (...args) => spawnSync(process.execPath, [script, ...args], { encoding: 'utf8' });
  const created = run('--create', ...args, output);
  assert.equal(created.status, 0, created.stderr);
  const record = readFileSync(output, 'utf8');
  const verified = run('--verify', output, transfer);
  assert.equal(verified.status, 0, verified.stderr);
  const repeated = run('--create', ...args, output);
  assert.notEqual(repeated.status, 0);
  assert.match(repeated.stderr, /EEXIST/u);
  assert.equal(readFileSync(output, 'utf8'), record);
});
