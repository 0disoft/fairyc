import { recordedFiles } from './release-files.mjs';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { legacySmokeSchema, publishedFromSmoke, smokeSchema, verifyArchive, verifyPackageReceipt } from './release-downloads.mjs';
import { upgradeBaselineEvidence } from './release-upgrade-baseline.mjs';
import { distributionLinkerFlags } from './release-version.mjs';

const platformSchema = 'fairyc.release-platform/v1';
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
  return JSON.parse(readFileSync(path, 'utf8'));
}

function readSDKIdentity(bytes, revision, version) {
  const text = bytes.toString('utf8').replaceAll('\r\n', '\n');
  const current = /^Fairy C Stage 0\nproduct: (\S+)\ncompiler: [^\n]+\nsdk: (\S+) (\S+)\nlanguage: (\S+)\ndefault console: fairyc-language\/(?:22|23) \(SDK \S+\)\nruntime: (\S+)\nrevision: ([0-9a-f]{40})\nmodified: false\n$/u.exec(text);
  if (current) {
    assert.equal(current[1], version, 'installed product version differs');
    const language = /^v[012]\./u.test(version) ? 22 : 23;
    assert.ok(text.includes('\ndefault console: fairyc-language/' + language + ' ('), 'installed console language differs');
    assert.equal(current[6], revision, 'invalid installed compiler identity or revision');
    return { identity: current[2], version: current[3], language_revision: current[4], runtime_abi: current[5] };
  }
  assert.match(version, /^v[01]\./u, "missing installed product and default console");
  const match = /^Fairy C Stage 0\ncompiler: [^\n]+\nsdk: (\S+) (\S+)\nlanguage: (\S+)\nruntime: (\S+)\nrevision: ([0-9a-f]{40})\nmodified: false\n$/u.exec(text);
  assert.ok(match && match[5] === revision, 'invalid installed compiler identity or revision');
  return { identity: match[1], version: match[2], language_revision: match[3], runtime_abi: match[4] };
}

function installedManifestDigest(platform, smoke) {
  const files = smoke.files_sha256;
  const names = recordedFiles(platform === 'win32/x64', smoke);
  assert.deepEqual(Object.keys(files ?? {}).sort(), names.sort(), 'unexpected installed file set for ' + platform);

  // The smoke runner records these hashes in checksum manifest order.
  const lines = Object.entries(files).map(([name, digest]) => {
    assert.match(digest, digestPattern, 'invalid installed SHA-256 for ' + name);
    return `${digest}  ${name}\n`;
  });
  return sha256(lines.join(''));
}

function readInputs(packagingPath, smokePath) {
  return {
    packaging: readFileSync(packagingPath, 'utf8'),
    smoke: readFileSync(smokePath, 'utf8'),
    identity: readFileSync(join(dirname(smokePath), 'compiler-identity.log'), 'utf8'),
  };
}

async function platformRecord(platform, directory, inputs) {
  const smoke = JSON.parse(inputs.smoke);
  assert.equal(smoke.platform, platform, 'installed smoke platform differs');
  assert.ok(smoke.schema === smokeSchema || smoke.schema === legacySmokeSchema, 'unexpected installed smoke receipt schema');
  assert.equal(typeof smoke.release_version, 'string');
  distributionLinkerFlags(smoke.release_version);
  assert.match(smoke.revision, /^[0-9a-f]{40}$/u, 'expected full source revision');
  const withUpgrade = smoke.schema === smokeSchema;
  const steps = withUpgrade ? installedSmokeStepNames : legacyInstalledSmokeSteps;
  assert.deepEqual(smoke.steps?.map(step => step.name), steps,
    'incomplete installed smoke steps for ' + platform);
  if (withUpgrade) {
    assert.deepEqual(smoke.upgrade_baseline, upgradeBaselineEvidence(platform, smoke.upgrade_baseline?.version), 'upgrade baseline differs for ' + platform);
    assert.notEqual(smoke.upgrade_baseline.compiler_sha256, smoke.files_sha256?.[platform === 'win32/x64' ? 'fairyc.exe' : 'fairyc'],
      'baseline and candidate compilers are identical for ' + platform);
  }

  const checksumsSHA256 = installedManifestDigest(platform, smoke);
  const packaging = JSON.parse(inputs.packaging);
  assert.equal(packaging.file_set, smoke.file_set, 'package and installation file sets differ');
  const archive = await verifyPackageReceipt(directory, packaging, {
    platform, version: smoke.release_version, revision: smoke.revision, checksumsSHA256,
  });
  assert.deepEqual(archive, smoke.archive, 'packaged and installed archive differ for ' + platform);
  assert.match(packaging.go_version, /^go\d+\.\d+\.\d+$/u, 'expected a Go distribution version');

  const identityLog = Buffer.from(inputs.identity, 'utf8');
  return {
    sdk: readSDKIdentity(identityLog, smoke.revision, smoke.release_version),
    goVersion: packaging.go_version,
    record: {
      archive: { ...archive, bytes: packaging.archive_bytes },
      installed: { checksums_sha256: checksumsSHA256, files_sha256: smoke.files_sha256, steps,
        ...(withUpgrade && { upgrade_baseline: smoke.upgrade_baseline }) },
      evidence_sha256: { packaging: sha256(inputs.packaging), smoke: sha256(inputs.smoke), compiler_identity: sha256(identityLog) },
    },
  };
}

// Carry the original receipt text so a recipient can reproduce the same
// evidence hashes after transferring the archive and its sidecar.
export async function createPlatformRecord(packagePath, smokePath) {
  const inputs = readInputs(packagePath, smokePath);
  const smoke = JSON.parse(inputs.smoke);
  assert.ok(platforms.includes(smoke.platform), 'expected an AMD64 platform');
  assert.equal(smoke.schema, smokeSchema, 'platform records require upgrade evidence');
  const checked = await platformRecord(smoke.platform, dirname(packagePath), inputs);
  return { schema: platformSchema, platform: smoke.platform, version: smoke.release_version,
    revision: smoke.revision, ...checked, inputs };
}

export async function verifyPlatformRecord(record, directory) {
  assert.equal(record.schema, platformSchema, 'unexpected platform record schema');
  assert.ok(platforms.includes(record.platform), 'expected an AMD64 platform');
  const smoke = JSON.parse(record.inputs.smoke);
  assert.equal(smoke.schema, smokeSchema, 'platform records require upgrade evidence');
  assert.equal(record.version, smoke.release_version);
  assert.equal(record.revision, smoke.revision);
  const checked = await platformRecord(record.platform, directory, record.inputs);
  assert.deepEqual(record.record, checked.record, 'platform evidence differs');
  assert.deepEqual(record.sdk, checked.sdk, 'platform SDK differs');
  assert.equal(record.goVersion, checked.goVersion, 'platform Go version differs');
  return checked;
}

export async function combinePlatformRecords(linux, windows, directory) {
  const left = await verifyPlatformRecord(linux, directory);
  const right = await verifyPlatformRecord(windows, directory);
  const release = publishedFromSmoke(JSON.parse(linux.inputs.smoke), JSON.parse(windows.inputs.smoke));
  return combineEvidence(release, smokeSchema, left, right);
}

export async function createCandidateRecord(linuxPackage, linuxSmokePath, windowsPackage, windowsSmokePath) {
  const linuxInputs = readInputs(linuxPackage, linuxSmokePath);
  const windowsInputs = readInputs(windowsPackage, windowsSmokePath);
  const linuxSmoke = JSON.parse(linuxInputs.smoke);
  const windowsSmoke = JSON.parse(windowsInputs.smoke);
  const release = publishedFromSmoke(linuxSmoke, windowsSmoke);
  const linux = await platformRecord('linux/x64', dirname(linuxPackage), linuxInputs);
  const windows = await platformRecord('win32/x64', dirname(windowsPackage), windowsInputs);
  return combineEvidence(release, linuxSmoke.schema, linux, windows);
}

function combineEvidence({ version, revision }, installedSchema, linux, windows) {
  assert.equal(linux.record.installed.upgrade_baseline?.version,
    windows.record.installed.upgrade_baseline?.version, 'upgrade baseline versions differ');
  assert.deepEqual(windows.sdk, linux.sdk, 'installed SDK identities differ');
  assert.equal(windows.goVersion, linux.goVersion, 'packaging Go versions differ');
  return { schema: installedSchema === smokeSchema ? schema : legacySchema, version, revision, sdk: linux.sdk, go_version: linux.goVersion,
    platforms: { 'linux/x64': linux.record, 'win32/x64': windows.record } };
}

export async function verifyCandidateArchives(record, directory) {
  assert.ok(record.schema === schema || record.schema === legacySchema, 'unexpected candidate record schema');
  distributionLinkerFlags(record.version);
  assert.match(record.revision, /^[0-9a-f]{40}$/u, 'expected full source revision');
  assert.deepEqual(Object.keys(record.platforms ?? {}).sort(), platforms);
  if (record.schema === schema) {
    assert.equal(record.platforms['linux/x64'].installed?.upgrade_baseline?.version,
      record.platforms['win32/x64'].installed?.upgrade_baseline?.version, 'upgrade baseline versions differ');
  }
  for (const platform of platforms) {
    const { archive, installed } = record.platforms[platform];
    if (record.schema === schema) {
      assert.deepEqual(installed?.steps, installedSmokeStepNames, 'incomplete installed smoke steps for ' + platform);
      assert.deepEqual(installed?.upgrade_baseline, upgradeBaselineEvidence(platform, installed?.upgrade_baseline?.version), 'upgrade baseline differs for ' + platform);
    }
    assert.ok(Number.isSafeInteger(archive?.bytes) && archive.bytes > 0, 'invalid archive size for ' + platform);
    await verifyArchive(directory, platform, archive, archive.bytes);
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const [command, ...args] = process.argv.slice(2);
  if (command === '--platform' && args.length === 3) {
    const [packaging, smoke, output] = args;
    const record = await createPlatformRecord(packaging, smoke);
    writeFileSync(output, JSON.stringify(record, null, 2) + '\n', { flag: 'wx' });
    console.log('PASS', record.platform, record.version, output);
  } else if (command === '--verify-platform' && args.length === 2) {
    const record = readEvidence(args[0]);
    await verifyPlatformRecord(record, args[1]);
    console.log('PASS', record.platform, record.version);
  } else if (command === '--combine' && args.length === 4) {
    const [linux, windows, directory, output] = args;
    const record = await combinePlatformRecords(readEvidence(linux), readEvidence(windows), directory);
    writeFileSync(output, JSON.stringify(record, null, 2) + '\n', { flag: 'wx' });
    console.log('PASS', record.version, record.revision, output);
  } else if (command === '--create' && args.length === 5) {
    const [linuxPackage, linuxSmoke, windowsPackage, windowsSmoke, output] = args;
    const record = await createCandidateRecord(linuxPackage, linuxSmoke, windowsPackage, windowsSmoke);
    writeFileSync(output, JSON.stringify(record, null, 2) + '\n', { flag: 'wx' });
    console.log(`PASS ${record.version} ${record.revision} ${output}`);
  } else if (command === '--verify' && args.length === 2) {
    const [input, directory] = args;
    const record = readEvidence(input);
    await verifyCandidateArchives(record, directory);
    console.log(`PASS ${record.version} ${record.revision} Windows and Linux archives`);
  } else {
    console.error('usage: node tools/release-candidate-record.mjs --create <linux-package> <linux-smoke> <windows-package> <windows-smoke> <output>');
    console.error('       node tools/release-candidate-record.mjs --verify <record> <archive-directory>');
    console.error('       node tools/release-candidate-record.mjs --platform <package> <smoke> <output>');
    console.error('       node tools/release-candidate-record.mjs --verify-platform <record> <archive-directory>');
    console.error('       node tools/release-candidate-record.mjs --combine <linux-record> <windows-record> <archive-directory> <output>');
    process.exitCode = 2;
  }
}
