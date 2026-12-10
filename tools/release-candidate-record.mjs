import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { publishedFromSmoke, smokeSchema, verifyArchive, verifyPackageReceipt } from './release-downloads.mjs';
import { upgradeBaselineEvidence } from './release-upgrade-baseline.mjs';
import { distributionLinkerFlags } from './release-version.mjs';

const legacySchema = 'fairyc.release-candidate/v1';
const schema = 'fairyc.release-candidate/v2';
const platforms = ['linux/x64', 'win32/x64'];
const digestPattern = /^[0-9a-f]{64}$/u;

export const installedGoGates = [
  ['locked-workspace', './internal/cli', 'TestReleaseInstalledLockedWorkspace'],
  ['check-cache', './internal/cli', 'TestReleaseInstalledCheckCache'],
  ['check-json', './internal/cli', 'TestReleaseInstalledCheckJSON'],
  ['native-example', './internal/cli', 'TestTaskManagerInstalledNativeSmoke'],
  ['c-consumer', './internal/cli', 'TestCABIInstalledBundle'],
  ['cmake-consumer', './internal/cli', 'TestCABIInstalledCMakeBundle'],
  ['cxx23-consumer', './internal/cli', 'TestCABIInstalledCXX23Bundle'],
  ['library-verification', './internal/cli', 'TestCABIInstalledLibraryVerification'],
  ['locked-offline-fetch', './internal/cli', 'TestReleaseInstalledLockedOfflineFetch'],
  ['source-bundle', './internal/cli', 'TestReleaseInstalledSourceBundle'],
  ['signed-update-review', './internal/cli', 'TestReleaseInstalledRegistryUpdateReview'],
  ['editor-sdk', './internal/languageserver', 'TestEditorUsesLockedSDKAcrossUnsavedEdits'],
  ['installed-upgrade', './internal/cli', 'TestReleaseInstalledUpgrade'],
];

export const installedSmokeStepNames = [
  'source-revision', 'cli-preflight', 'compiler-identity', 'compiler-release',
  'lsp-release', 'doctor', 'lsp-protocol', 'installed-starter',
  ...installedGoGates.map(([name]) => name), 'packet-ledger',
];

const legacyInstalledSmokeSteps = installedSmokeStepNames.filter(name => name !== 'installed-upgrade');

function sha256(bytes) {
  return createHash('sha256').update(bytes).digest('hex');
}

function readEvidence(path) {
  const bytes = readFileSync(path);
  return { data: JSON.parse(bytes.toString('utf8')), sha256: sha256(bytes) };
}

function readSDKIdentity(bytes, revision) {
  const text = bytes.toString('utf8').replaceAll('\r\n', '\n');
  const match = /^Fairy C Stage 0\ncompiler: [^\n]+\nsdk: (\S+) (\S+)\nlanguage: (\S+)\nruntime: (\S+)\nrevision: ([0-9a-f]{40})\nmodified: false\n$/u.exec(text);
  assert.ok(match && match[5] === revision, 'invalid installed compiler identity or revision');
  return { identity: match[1], version: match[2], language_revision: match[3], runtime_abi: match[4] };
}

function installedManifestDigest(platform, files) {
  const extension = platform === 'win32/x64' ? '.exe' : '';
  const names = ['README.txt', 'LICENSE', 'LICENSING.md', 'THIRD_PARTY_NOTICES.md', 'GO-LICENSE.txt',
    'fairyc' + extension, 'fairyc-lsp' + extension];
  assert.deepEqual(Object.keys(files ?? {}).sort(), names.sort(), 'unexpected installed file set for ' + platform);

  // The smoke runner records these hashes in checksum manifest order.
  const lines = Object.entries(files).map(([name, digest]) => {
    assert.match(digest, digestPattern, 'invalid installed SHA-256 for ' + name);
    return `${digest}  ${name}\n`;
  });
  return sha256(lines.join(''));
}

async function platformRecord(platform, packagingPath, smokePath, smokeEvidence) {
  const smoke = smokeEvidence.data;
  const withUpgrade = smoke.schema === smokeSchema;
  const steps = withUpgrade ? installedSmokeStepNames : legacyInstalledSmokeSteps;
  assert.deepEqual(smoke.steps?.map(step => step.name), steps,
    'incomplete installed smoke steps for ' + platform);
  if (withUpgrade) {
    assert.deepEqual(smoke.upgrade_baseline, upgradeBaselineEvidence(platform), 'upgrade baseline differs for ' + platform);
    assert.notEqual(smoke.upgrade_baseline.compiler_sha256, smoke.files_sha256?.[platform === 'win32/x64' ? 'fairyc.exe' : 'fairyc'],
      'baseline and candidate compilers are identical for ' + platform);
  }

  const checksumsSHA256 = installedManifestDigest(platform, smoke.files_sha256);
  const packaging = readEvidence(packagingPath);
  const archive = await verifyPackageReceipt(dirname(packagingPath), packaging.data, {
    platform, version: smoke.release_version, revision: smoke.revision, checksumsSHA256,
  });
  assert.deepEqual(archive, smoke.archive, 'packaged and installed archive differ for ' + platform);
  assert.match(packaging.data.go_version, /^go\d+\.\d+\.\d+$/u, 'expected a Go distribution version');

  const identityLog = readFileSync(join(dirname(smokePath), 'compiler-identity.log'));
  return {
    sdk: readSDKIdentity(identityLog, smoke.revision),
    goVersion: packaging.data.go_version,
    record: {
      archive: { ...archive, bytes: packaging.data.archive_bytes },
      installed: { checksums_sha256: checksumsSHA256, files_sha256: smoke.files_sha256, steps,
        ...(withUpgrade && { upgrade_baseline: smoke.upgrade_baseline }) },
      evidence_sha256: { packaging: packaging.sha256, smoke: smokeEvidence.sha256, compiler_identity: sha256(identityLog) },
    },
  };
}

export async function createCandidateRecord(linuxPackage, linuxSmokePath, windowsPackage, windowsSmokePath) {
  const linuxSmoke = readEvidence(linuxSmokePath);
  const windowsSmoke = readEvidence(windowsSmokePath);
  const { version, revision } = publishedFromSmoke(linuxSmoke.data, windowsSmoke.data);
  const linux = await platformRecord('linux/x64', linuxPackage, linuxSmokePath, linuxSmoke);
  const windows = await platformRecord('win32/x64', windowsPackage, windowsSmokePath, windowsSmoke);
  assert.deepEqual(windows.sdk, linux.sdk, 'installed SDK identities differ');
  assert.equal(windows.goVersion, linux.goVersion, 'packaging Go versions differ');
  return { schema: linuxSmoke.data.schema === smokeSchema ? schema : legacySchema, version, revision, sdk: linux.sdk, go_version: linux.goVersion,
    platforms: { 'linux/x64': linux.record, 'win32/x64': windows.record } };
}

export async function verifyCandidateArchives(record, directory) {
  assert.ok(record.schema === schema || record.schema === legacySchema, 'unexpected candidate record schema');
  distributionLinkerFlags(record.version);
  assert.match(record.revision, /^[0-9a-f]{40}$/u, 'expected full source revision');
  assert.deepEqual(Object.keys(record.platforms ?? {}).sort(), platforms);
  for (const platform of platforms) {
    const { archive, installed } = record.platforms[platform];
    if (record.schema === schema) {
      assert.deepEqual(installed?.steps, installedSmokeStepNames, 'incomplete installed smoke steps for ' + platform);
      assert.deepEqual(installed?.upgrade_baseline, upgradeBaselineEvidence(platform), 'upgrade baseline differs for ' + platform);
    }
    assert.ok(Number.isSafeInteger(archive?.bytes) && archive.bytes > 0, 'invalid archive size for ' + platform);
    await verifyArchive(directory, platform, archive, archive.bytes);
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const [command, ...args] = process.argv.slice(2);
  if (command === '--create' && args.length === 5) {
    const [linuxPackage, linuxSmoke, windowsPackage, windowsSmoke, output] = args;
    const record = await createCandidateRecord(linuxPackage, linuxSmoke, windowsPackage, windowsSmoke);
    writeFileSync(output, JSON.stringify(record, null, 2) + '\n', { flag: 'wx' });
    console.log(`PASS ${record.version} ${record.revision} ${output}`);
  } else if (command === '--verify' && args.length === 2) {
    const [input, directory] = args;
    const record = readEvidence(input).data;
    await verifyCandidateArchives(record, directory);
    console.log(`PASS ${record.version} ${record.revision} Windows and Linux archives`);
  } else {
    console.error('usage: node tools/release-candidate-record.mjs --create <linux-package> <linux-smoke> <windows-package> <windows-smoke> <output>');
    console.error('       node tools/release-candidate-record.mjs --verify <record> <archive-directory>');
    process.exitCode = 2;
  }
}
