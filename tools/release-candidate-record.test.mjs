import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { combinePlatformRecords, createCandidateRecord, createPlatformRecord, installedSmokeStepNames, verifyCandidateArchives, verifyPlatformRecord } from './release-candidate-record.mjs';
import { legacySmokeSchema, smokeSchema } from './release-downloads.mjs';
import { upgradeBaselineEvidence, verifyUpgradeBaseline } from './release-upgrade-baseline.mjs';

const revision = 'a'.repeat(40);
const version = 'v0.39.0';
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
    const smoke = { schema: smokeSchema, release_version: version, revision, platform,
      archive: { name: archiveName, sha256: digest }, files_sha256: hashes,
      upgrade_baseline: upgradeBaselineEvidence(platform),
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
  assert.equal(record.schema, 'fairyc.release-candidate/v2');
  assert.equal(record.revision, revision);
  assert.equal(record.version, version);
  assert.equal(record.go_version, 'go1.27.1');
  assert.deepEqual(record.sdk, { identity: 'fairyc-sdk-stdlib/0', version: '0.0.0-stage0.88',
    language_revision: 'fairyc-language/20', runtime_abi: 'fairyc-runtime/0' });
  for (const { packaging, smoke, packagePath, identity, smokePath } of [linux, windows]) {
    const platform = record.platforms[smoke.platform];
    assert.deepEqual(platform.archive, { ...smoke.archive, bytes: packaging.archive_bytes });
    assert.deepEqual(platform.installed.steps, installedSmokeStepNames);
    assert.deepEqual(platform.installed.upgrade_baseline, upgradeBaselineEvidence(smoke.platform));
    assert.deepEqual(platform.evidence_sha256, { packaging: sha256(readFileSync(packagePath)),
      smoke: sha256(readFileSync(smokePath)), compiler_identity: sha256(identity) });
  }
  await verifyCandidateArchives(record, transfer);
  const baseline = record.platforms['win32/x64'].installed.upgrade_baseline;
  baseline.compiler_sha256 = '0'.repeat(64);
  await assert.rejects(verifyCandidateArchives(record, transfer), /upgrade baseline differs/u);
  Object.assign(baseline, upgradeBaselineEvidence('win32/x64'));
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
  const upgrade = windows.smoke.steps.findIndex(step => step.name === 'installed-upgrade');
  const [step] = windows.smoke.steps.splice(upgrade, 1);
  windows.writeReceipts();
  await assert.rejects(createCandidateRecord(...args), /incomplete installed smoke steps/u);
  windows.smoke.steps.splice(upgrade, 0, step);
  delete windows.smoke.upgrade_baseline;
  windows.writeReceipts();
  await assert.rejects(createCandidateRecord(...args), /upgrade baseline differs/u);
  windows.smoke.upgrade_baseline = upgradeBaselineEvidence('win32/x64');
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

test('reads historical receipts without treating them as upgrade evidence', async t => {
  const { args, linux, windows, transfer } = fixture(t);
  for (const fixture of [linux, windows]) {
    fixture.smoke.schema = legacySmokeSchema;
    fixture.smoke.release_version = fixture.packaging.release_version = 'v0.30.0';
    fixture.smoke.steps = fixture.smoke.steps.filter(step => step.name !== 'installed-upgrade');
    delete fixture.smoke.upgrade_baseline;
    fixture.writeReceipts();
  }
  const record = await createCandidateRecord(...args);
  assert.equal(record.schema, 'fairyc.release-candidate/v1');
  assert.equal(record.platforms['win32/x64'].installed.upgrade_baseline, undefined);
  await verifyCandidateArchives(record, transfer);
  windows.smoke.schema = smokeSchema;
  windows.writeReceipts();
  await assert.rejects(createCandidateRecord(...args), /schema versions differ/u);
});

test('checks the prior compiler bytes before executing the upgrade gate', async t => {
  const { root } = fixture(t);
  writeFileSync(join(root, 'fairyc'), 'unverified binary');
  await assert.rejects(verifyUpgradeBaseline(root, 'linux/x64'), /does not match a published v0.39.0 or v0.31.0 SHA-256/u);
  await assert.rejects(verifyUpgradeBaseline('relative-path', 'linux/x64'), /requires an absolute/u);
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
  const linux = join(root, 'linux.json');
  const windows = join(root, 'windows.json');
  const combined = join(root, 'combined.json');
  for (const [packaging, smoke, file] of [[args[0], args[1], linux], [args[2], args[3], windows]]) {
    assert.equal(run('--platform', packaging, smoke, file).status, 0);
    assert.equal(run('--verify-platform', file, transfer).status, 0);
  }
  assert.equal(run('--combine', linux, windows, transfer, combined).status, 0);
  assert.equal(readFileSync(combined, 'utf8'), record);
  const repeated = run('--create', ...args, output);
  assert.notEqual(repeated.status, 0);
  assert.match(repeated.stderr, /EEXIST/u);
  assert.equal(readFileSync(output, 'utf8'), record);
});

test('reuses standalone v0.39.0 upgrade evidence and detects changed inputs', async t => {
  const { linux, windows, args, transfer } = fixture(t);
  for (const host of [linux, windows]) {
    host.smoke.release_version = host.packaging.release_version = 'v0.51.0';
    host.smoke.upgrade_baseline = upgradeBaselineEvidence(host.smoke.platform, 'v0.39.0');
    host.writeReceipts();
  }
  const ubuntu = await createPlatformRecord(linux.packagePath, linux.smokePath);
  await verifyPlatformRecord(ubuntu, transfer);
  const win = await createPlatformRecord(windows.packagePath, windows.smokePath);
  assert.deepEqual(await combinePlatformRecords(ubuntu, win, transfer), await createCandidateRecord(...args));
  await assert.rejects(combinePlatformRecords(ubuntu, ubuntu, transfer), /platform differs/u);
  windows.smoke.upgrade_baseline = upgradeBaselineEvidence('win32/x64', 'v0.31.0');
  windows.writeReceipts();
  const older = await createPlatformRecord(windows.packagePath, windows.smokePath);
  await assert.rejects(combinePlatformRecords(ubuntu, older, transfer), /baseline versions differ/u);
  ubuntu.inputs.smoke += ' ';
  await assert.rejects(verifyPlatformRecord(ubuntu, transfer), /platform evidence differs/u);
  linux.smoke.upgrade_baseline.revision = '0'.repeat(40);
  linux.writeReceipts();
  await assert.rejects(createPlatformRecord(linux.packagePath, linux.smokePath), /baseline differs/u);
});

test('binds v2 product identity to the installed release', async t => {
  const { linux } = fixture(t);
  linux.smoke.release_version = linux.packaging.release_version = 'v2.14.0';
  linux.smoke.upgrade_baseline = upgradeBaselineEvidence(linux.smoke.platform, 'v0.39.0');
  linux.writeReceipts();
  const read = () => createPlatformRecord(linux.packagePath, linux.smokePath);
  await assert.rejects(read(), /missing installed product/u);
  const identity = linux.identity.replace('compiler:', 'product: v2.14.0\ncompiler:')
    .replace('runtime:', 'default console: fairyc-language/22 (SDK 2.2.0)\nruntime:');
  writeFileSync(linux.identityPath, identity);
  assert.equal((await read()).version, 'v2.14.0');
  writeFileSync(linux.identityPath, identity.replace('v2.14.0', 'v2.13.0'));
  await assert.rejects(read(), /product version differs/u);
});

test('v2.96 requires both notices in each installed manifest', async t => {
  const { linux, windows } = fixture(t);
  for (const f of [linux, windows]) {
    f.smoke.release_version = f.packaging.release_version = 'v2.96.0';
    f.smoke.upgrade_baseline = upgradeBaselineEvidence(f.smoke.platform, 'v0.39.0');
    const read = () => createPlatformRecord(f.packagePath, f.smokePath);
    f.writeReceipts();
    await assert.rejects(read(), /missing release file set/u);
    f.smoke.file_set = f.packaging.file_set = 'fairyc.release-files/v2';
    const hashes = f.smoke.files_sha256;
    for (const name of ['NOTICE', 'LICENSE-LLVM-EXCEPTION']) {
      hashes[name] = sha256(name);
    }
    const key = f === linux ? 'checksums_sha256' : 'preview_checksums_sha256';
    f.packaging[key] = sha256(Object.entries(hashes).map(([name, digest]) => digest + '  ' + name + '\n').join(''));
    f.writeReceipts();
    writeFileSync(f.identityPath, f.identity.replaceAll('\r\n', '\n').replace('compiler:', 'product: v2.96.0\ncompiler:')
      .replace('runtime:', 'default console: fairyc-language/22 (SDK 2.2.0)\nruntime:'));
    assert.equal((await read()).version, 'v2.96.0');
    const v2 = readFileSync(f.identityPath, 'utf8');
    f.smoke.release_version = f.packaging.release_version = 'v3.0.0';
    f.writeReceipts();
    writeFileSync(f.identityPath, v2.replace('v2.96.0', 'v3.0.0'));
    await assert.rejects(read(), /console language differs/u);
    writeFileSync(f.identityPath, v2.replace('v2.96.0', 'v3.0.0').replace('language/22', 'language/23'));
    assert.equal((await read()).version, 'v3.0.0');
    f.smoke.release_version = f.packaging.release_version = 'v2.96.0';
    writeFileSync(f.identityPath, v2);
    for (const name of ['NOTICE', 'LICENSE-LLVM-EXCEPTION']) {
      delete hashes[name];
      f.writeReceipts();
      await assert.rejects(read(), /unexpected installed file set/u);
      hashes[name] = sha256(name);
    }
  }
});

test('consumer decisions use both checked platform records and actual archives', async t => {
  const { releaseIdentity } = await import('./consumer-v4/decision.mjs');
  const { linux, windows, transfer } = fixture(t);
  for (const [name, data] of Object.entries({linux, windows})) {
    const record = await createPlatformRecord(data.packagePath, data.smokePath);
    writeFileSync(join(transfer, name + '.json'), JSON.stringify(record, null, 2) + '\n');
  }
  const candidate = await releaseIdentity(transfer);
  assert.equal(candidate.revision, revision);
  assert.equal(candidate.product, version);
  assert.equal(candidate.platforms['win32/x64'].compiler, windows.smoke.files_sha256['fairyc.exe']);
  assert.equal(candidate.platforms['linux/x64'].lsp, linux.smoke.files_sha256['fairyc-lsp']);
  writeFileSync(join(transfer, windows.smoke.archive.name), 'mismatch');
  await assert.rejects(releaseIdentity(transfer), /archive size differs/u);
});
