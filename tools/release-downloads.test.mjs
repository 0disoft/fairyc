import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { publishedFromSmoke, synchronizeDownloadSection, synchronizeTranslatedDownloadSection, verifyPackagedInstall } from './release-downloads.mjs';

const version = 'v0.20.0';
const revision = 'a'.repeat(40);
const checksumsSHA256 = 'c'.repeat(64);
const linuxArchive = 'fairyc-linux-amd64-candidate.tar.gz';
const windowsArchive = 'fairyc-windows-amd64-preview-candidate.zip';
const arm64Archive = 'fairyc-linux-arm64-preview-candidate.tar.gz';

test('download sections detect drift and keep the surrounding Markdown', () => {
  const parts = ['# Example', '<!-- published-release:start -->', 'old download', '<!-- published-release:end -->', 'historical notes'];
  const original = parts.join('\r\n') + '\r\n';
  assert.throws(() => synchronizeDownloadSection(original, 'new download', 'README.md', false), /stale release downloads/u);
  const updated = synchronizeDownloadSection(original, 'new download', 'README.md', true);
  assert.equal(updated, original.replace('old download', 'new download'));
  assert.equal(synchronizeDownloadSection(updated, 'new download', 'README.md', false), updated);
  assert.throws(() => synchronizeDownloadSection(original + original, 'new download', 'README.md', true), /expected one/u);
});

test('translated downloads update the release label and link without changing localized text', () => {
  const guide = 'docs/ops/release.md#published-linux-and-windows-amd64-release';
  const name = 'README.ko.md';
  const original = [
    '# 설치', '<!-- published-release:start -->',
    'v0.3.0에서 업그레이드할 때 [v0.19.0-preview.2 릴리스와 $& 체크섬](old.html)을 확인하세요.',
    '<!-- published-release:end -->', '이전 릴리스 v0.19.0-preview.2', '',
  ].join('\r\n');
  const expected = original.replace('v0.19.0-preview.2 릴리스', 'v0.20.0 릴리스').replace('old.html', guide);
  assert.throws(() => synchronizeTranslatedDownloadSection(original, version, name, false), /README\.ko\.md has stale/u);
  assert.equal(synchronizeTranslatedDownloadSection(original, version, name, true), expected);
  assert.equal(synchronizeTranslatedDownloadSection(expected, version, name, false), expected);
  assert.equal(synchronizeTranslatedDownloadSection(expected, version, name, true), expected);
  assert.throws(() => synchronizeTranslatedDownloadSection(expected.replace('[v0.20.0', '['), version, name, true), /one release tag/u);
  assert.throws(() => synchronizeTranslatedDownloadSection(expected.replace('을 확인하세요.', '와 [다른 링크](somewhere)를 확인하세요.'), version, name, true), /one translated release download link/u);
});

test('publication metadata requires archive-backed smoke receipts for the same revision', () => {
  const common = { schema: 'fairyc.release-candidate-smoke/v1', release_version: version, revision };
  const linux = { ...common, platform: 'linux/x64', archive: { name: linuxArchive, sha256: 'a'.repeat(64) } };
  const windows = { ...common, platform: 'win32/x64', archive: { name: windowsArchive, sha256: 'b'.repeat(64) } };
  assert.deepEqual(publishedFromSmoke(linux, windows), { schema: 'fairyc.published-release/v1', version, revision,
    archives: { 'linux/x64': linux.archive, 'win32/x64': windows.archive } });
  assert.throws(() => publishedFromSmoke(linux, { ...windows, revision: 'b'.repeat(40) }), /revisions differ/u);
  assert.throws(() => publishedFromSmoke(linux, { ...windows, release_version: 'v0.19.0' }), /versions differ/u);
  assert.throws(() => publishedFromSmoke(linux, { ...windows, archive: undefined }), /unexpected archive name/u);
  assert.throws(() => publishedFromSmoke({ ...linux, platform: 'linux/arm64' }, windows), /installed smoke platform differs/u);
});

test('packaging evidence binds the tested installation, archive, and sidecar', async t => {
  for (const [name, platform, identity] of [
    [linuxArchive, 'linux/x64', { schema: 'fairyc.local-linux-release-candidate/v1', platform: 'linux/amd64',
      revision, checksums_sha256: checksumsSHA256 }],
    [windowsArchive, 'win32/x64', { schema: 'fairyc.local-starter-smoke/v2', platform: 'win32/x64',
      vcs_revision: revision, preview_checksums_sha256: checksumsSHA256 }],
    [arm64Archive, 'linux/arm64', { schema: 'fairyc.local-linux-arm64-preview-candidate/v1', platform: 'linux/arm64',
      target: 'aarch64-linux-gnu', revision, checksums_sha256: checksumsSHA256 }],
  ]) {
    await t.test(platform, async t => {
      const root = mkdtempSync(join(tmpdir(), 'fairyc-release-downloads-'));
      t.after(() => rmSync(root, { recursive: true, force: true }));
      const path = join(root, name);
      const receipt = join(root, 'receipt.json');
      const sha256 = createHash('sha256').update('archive').digest('hex');
      const checksum = sha256 + '  ' + name + '\n';
      const install = { platform, version, revision, checksumsSHA256 };
      writeFileSync(path, 'archive');
      writeFileSync(path + '.sha256', checksum);
      const data = { ...identity, release_version: version, archive_sha256: sha256, archive_bytes: 7 };
      writeFileSync(receipt, JSON.stringify(data));
      assert.deepEqual(await verifyPackagedInstall(receipt, install), { name, sha256 });
      if (platform === 'linux/arm64') {
        for (const [host, mode, execution, lsp] of [
          ['linux/amd64', 'cross', 'not-run', 'not-run'],
          ['linux/arm64', 'native', 'identity-and-lsp', 'passed'],
        ]) {
          const packaging = { host, mode, execution };
          const current = { ...data, packaging, lsp_protocol: lsp };
          writeFileSync(receipt, JSON.stringify(current));
          assert.deepEqual(await verifyPackagedInstall(receipt, install), { name, sha256, packaging });
          writeFileSync(receipt, JSON.stringify({ ...current, lsp_protocol: 'unknown' }));
          await assert.rejects(verifyPackagedInstall(receipt, install), /LSP mismatch/u);
          writeFileSync(receipt, JSON.stringify({ ...current, packaging: { ...packaging, execution: 'physical' } }));
          await assert.rejects(verifyPackagedInstall(receipt, install), /packaging evidence/u);
        }
        writeFileSync(receipt, JSON.stringify({ ...data, target: 'x86_64-linux-gnu' }));
        await assert.rejects(verifyPackagedInstall(receipt, install), /packaging target differs/u);
        writeFileSync(receipt, JSON.stringify(data));
      }
      await assert.rejects(verifyPackagedInstall(receipt, { ...install, checksumsSHA256: '0'.repeat(64) }),
        /installed checksum manifest differs/u);
      writeFileSync(path + '.sha256', checksum.replace(/^./u, sha256[0] === '0' ? '1' : '0'));
      await assert.rejects(verifyPackagedInstall(receipt, install), /sidecar differs/u);
      writeFileSync(path + '.sha256', checksum);
      writeFileSync(path, 'changed');
      await assert.rejects(verifyPackagedInstall(receipt, install), /archive SHA-256 differs/u);
    });
  }
});
