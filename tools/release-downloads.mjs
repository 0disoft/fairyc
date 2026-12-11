import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { createReadStream, lstatSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { verifyArm64Packaging } from './linux-release/arm64-smoke.mjs';
import { distributionLinkerFlags } from './release-version.mjs';

const repo = resolve(import.meta.dirname, '..');
const publishedPath = join(repo, 'docs/ops/published-release.json');
const releaseURL = 'https://github.com/0disoft/fairyc/releases';
const targets = {
  'linux/x64': {
    name: 'fairyc-linux-amd64-candidate.tar.gz', label: 'Linux GNU AMD64', extension: 'tar.gz',
    receiptSchema: 'fairyc.local-linux-release-candidate/v1', receiptPlatform: 'linux/amd64',
  },
  'win32/x64': {
    name: 'fairyc-windows-amd64-preview-candidate.zip', label: 'Windows AMD64', extension: 'ZIP',
    receiptSchema: 'fairyc.local-starter-smoke/v2', receiptPlatform: 'win32/x64',
  },
};
const arm64Preview = {
  name: 'fairyc-linux-arm64-preview-candidate.tar.gz', receiptPlatform: 'linux/arm64',
  receiptSchema: 'fairyc.local-linux-arm64-preview-candidate/v1', target: 'aarch64-linux-gnu',
};
const digestPattern = /^[0-9a-f]{64}$/u;
const revisionPattern = /^[0-9a-f]{40}$/u;
const publishedSchema = 'fairyc.published-release/v1';
export const legacySmokeSchema = 'fairyc.release-candidate-smoke/v1';
export const smokeSchema = 'fairyc.release-candidate-smoke/v2';
const start = '<!-- published-release:start -->';
const end = '<!-- published-release:end -->';
const downloadGuide = 'docs/ops/release.md#published-linux-and-windows-amd64-release';
const translatedReadmes = ['README.es.md', 'README.fr.md', 'README.hi.md', 'README.ko.md', 'README.zh.md'];

function readJSON(path) {
  return JSON.parse(readFileSync(path, 'utf8'));
}

function archiveProfile(platform) {
  return platform === 'linux/arm64' ? arm64Preview : targets[platform];
}

function validateArchive(platform, archive) {
  const profile = archiveProfile(platform);
  assert.ok(profile && archive?.name === profile.name, 'unexpected archive name for ' + platform);
  assert.match(archive.sha256, digestPattern, 'invalid archive SHA-256 for ' + platform);
}

function validatePublished(release) {
  assert.equal(release.schema, publishedSchema);
  assert.equal(typeof release.version, 'string');
  distributionLinkerFlags(release.version);
  assert.match(release.revision, revisionPattern, 'expected full source revision');
  assert.deepEqual(Object.keys(release.archives).sort(), Object.keys(targets).sort());
  for (const [platform, archive] of Object.entries(release.archives)) validateArchive(platform, archive);
  return release;
}

export async function verifyArchive(directory, platform, archive, size) {
  validateArchive(platform, archive);
  const path = join(directory, archive.name);
  const stat = lstatSync(path);
  assert.ok(stat.isFile() && stat.size > 0, 'expected regular archive: ' + archive.name);
  if (size !== undefined) assert.equal(stat.size, size, 'archive size differs: ' + archive.name);
  const sidecar = path + '.sha256';
  const sidecarStat = lstatSync(sidecar);
  const checksum = archive.sha256 + '  ' + archive.name + '\n';
  assert.ok(sidecarStat.isFile() && sidecarStat.size === checksum.length, 'invalid checksum sidecar: ' + archive.name);
  assert.equal(readFileSync(sidecar, 'utf8'), checksum, 'checksum sidecar differs: ' + archive.name);
  const hash = createHash('sha256');
  for await (const bytes of createReadStream(path)) hash.update(bytes);
  assert.equal(hash.digest('hex'), archive.sha256, 'archive SHA-256 differs: ' + archive.name);
}

// The packers already compare the archive round trip with the installed
// checksum manifest. Match that manifest and the archive to what smoke tests.
export async function verifyPackagedInstall(receiptPath, install) {
  return verifyPackageReceipt(dirname(receiptPath), readJSON(receiptPath), install);
}

export async function verifyPackageReceipt(directory, receipt, { platform, version, revision, checksumsSHA256 }) {
  const target = archiveProfile(platform);
  assert.ok(target, 'unknown packaging platform ' + platform);
  const windows = platform === 'win32/x64';
  assert.equal(receipt.schema, target.receiptSchema, 'unexpected packaging receipt schema');
  assert.equal(receipt.platform, target.receiptPlatform, 'packaging platform differs');
  if (target.target) assert.equal(receipt.target, target.target, 'packaging target differs');
  assert.equal(receipt.release_version, version, 'packaging release version differs');
  assert.equal(windows ? receipt.vcs_revision : receipt.revision, revision, 'packaging revision differs');
  assert.equal(windows ? receipt.preview_checksums_sha256 : receipt.checksums_sha256,
    checksumsSHA256, 'installed checksum manifest differs from packaging receipt');
  assert.ok(Number.isSafeInteger(receipt.archive_bytes) && receipt.archive_bytes > 0, 'invalid archive size');
  const archive = { name: target.name, sha256: receipt.archive_sha256 };
  if (platform === 'linux/arm64') {
    const packaging = verifyArm64Packaging(receipt);
    if (packaging) archive.packaging = packaging;
  }
  await verifyArchive(directory, platform, archive, receipt.archive_bytes);
  return archive;
}

export function publishedFromSmoke(linux, windows) {
  assert.ok(linux.schema === smokeSchema || linux.schema === legacySmokeSchema, 'unexpected installed smoke receipt schema');
  for (const [platform, receipt] of [['linux/x64', linux], ['win32/x64', windows]]) {
    assert.equal(receipt.schema, linux.schema, 'installed smoke schema versions differ');
    assert.equal(receipt.platform, platform, 'installed smoke platform differs');
    validateArchive(platform, receipt.archive);
  }
  assert.equal(linux.release_version, windows.release_version, 'installed smoke versions differ');
  assert.equal(linux.revision, windows.revision, 'installed smoke revisions differ');
  return validatePublished({
    schema: publishedSchema, version: linux.release_version, revision: linux.revision,
    archives: { 'linux/x64': linux.archive, 'win32/x64': windows.archive },
  });
}

function readmeSection(release) {
  return [
    `Download the [${release.version} release and SHA-256 sidecars](${downloadGuide})`,
    'for Linux GNU AMD64 or Windows AMD64. Verify the archive before extracting it,',
    'keep the license files with the executables, and run `fairyc --release-version`',
    'to confirm the installed version.',
  ].join('\n');
}

function releaseSection(release) {
  const download = releaseURL + '/download/' + release.version + '/';
  const lines = [
    '[' + release.version + '](' + releaseURL + '/tag/' + release.version + ') contains the unsigned',
    'Go Stage 0 compiler and language server for Linux GNU AMD64 and Windows AMD64,',
    'built from `' + release.revision + '`.', '',
  ];
  for (const [platform, { label, extension }] of Object.entries(targets)) {
    const { name, sha256 } = release.archives[platform];
    const url = download + name;
    lines.push('- ' + label + ' · [' + extension + '](' + url + ') · [SHA-256 sidecar](' + url + '.sha256)',
      '  Archive SHA-256 `' + sha256 + '`.');
  }
  lines.push('', 'Follow the [installation smoke guide](#local-installation-smoke) and confirm',
    '`fairyc --release-version` and `fairyc-lsp --release-version` both report `' + release.version + '`.');
  return lines.join('\n');
}

export function synchronizeDownloadSection(text, section, name, write) {
  const normalized = text.replaceAll('\r\n', '\n');
  const before = normalized.indexOf(start + '\n');
  const after = normalized.indexOf('\n' + end);
  assert.ok(before >= 0 && after >= before + start.length &&
    normalized.indexOf(start) === normalized.lastIndexOf(start) &&
    normalized.indexOf(end) === normalized.lastIndexOf(end), 'expected one published release section in ' + name);
  const bodyStart = before + start.length + 1;
  const body = typeof section === 'function' ? section(normalized.slice(bodyStart, after)) : section;
  const expected = normalized.slice(0, bodyStart) + body + normalized.slice(after);
  if (!write) assert.ok(normalized === expected, name + ' has stale release downloads; run node tools/release-downloads.mjs --write');
  return text.includes('\r\n') ? expected.replaceAll('\n', '\r\n') : expected;
}

export function synchronizeTranslatedDownloadSection(text, version, name, write) {
  return synchronizeDownloadSection(text, section => {
    const links = [...section.matchAll(/\[([^\]\n]+)\]\([^\n)]+\)/gu)];
    assert.equal(links.length, 1, name + ' must have one translated release download link');
    const [link, label] = links[0];
    const tag = /\bv\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.+-]+)?\b/gu;
    assert.equal([...label.matchAll(tag)].length, 1, name + ' must have one release tag in the link text');
    return section.replace(link, () => `[${label.replace(tag, version)}](${downloadGuide})`);
  }, name, write);
}

export function checkReleaseDownloads() {
  synchronizeDownloads(validatePublished(readJSON(publishedPath)), false);
}

export async function verifyPublishedAssets(directory) {
  const release = validatePublished(readJSON(publishedPath));
  for (const [platform, archive] of Object.entries(release.archives)) {
    await verifyArchive(directory, platform, archive);
    console.log('PASS ' + archive.name + ' ' + archive.sha256);
  }
}

function synchronizeDownloads(release, write) {
  const files = [['README.md', readmeSection(release)], ['docs/ops/release.md', releaseSection(release)]];
  const changes = files.map(([name, section]) => {
    const path = join(repo, name);
    const original = readFileSync(path, 'utf8');
    const updated = synchronizeDownloadSection(original, section, name, write);
    return { path, original, updated };
  });
  for (const name of translatedReadmes) {
    const path = join(repo, name);
    const original = readFileSync(path, 'utf8');
    const updated = synchronizeTranslatedDownloadSection(original, release.version, name, write);
    changes.push({ path, original, updated });
  }
  if (write) {
    for (const { path, original, updated } of changes) {
      if (original !== updated) writeFileSync(path, updated);
    }
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const args = process.argv.slice(2);
  if (args.length === 1 && args[0] === '--write') {
    synchronizeDownloads(validatePublished(readJSON(publishedPath)), true);
  } else if (args.length === 3 && args[0] === '--from-smoke') {
    const release = publishedFromSmoke(readJSON(args[1]), readJSON(args[2]));
    synchronizeDownloads(release, true);
    writeFileSync(publishedPath, JSON.stringify(release, null, 2) + '\n');
  } else if (args.length === 2 && args[0] === '--verify-assets') {
    await verifyPublishedAssets(args[1]);
  } else {
    assert.equal(args.length, 0, 'usage: node tools/release-downloads.mjs [--write | --from-smoke <linux-receipt> <windows-receipt> | --verify-assets <directory>]');
    checkReleaseDownloads();
    console.log('PASS published release downloads');
  }
}
