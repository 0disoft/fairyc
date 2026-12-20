import assert from 'node:assert/strict';

export const fileSet = 'fairyc.release-files/v2';
const original = ['LICENSE', 'LICENSING.md', 'THIRD_PARTY_NOTICES.md', 'GO-LICENSE.txt'];
export const notices = Object.freeze([...original, 'NOTICE', 'LICENSE-LLVM-EXCEPTION']);

export function releaseFiles(windows, schema = fileSet, hasLsp = true) {
  assert.ok(schema === fileSet || schema === 'fairyc.release-files/v1', 'unknown release file set');
  const suffix = windows ? '.exe' : '';
  const programs = ['fairyc' + suffix];
  if (hasLsp) programs.push('fairyc-lsp' + suffix);
  const docs = schema === fileSet ? notices : original;
  return windows ? ['README.txt', ...programs, ...docs] : [...programs, 'README.txt', ...docs];
}

// Only historical receipts may omit the file-set identifier.
export function recordedFiles(windows, receipt, hasLsp = true) {
  if (receipt.file_set !== undefined) {
    assert.equal(receipt.file_set, fileSet, 'unknown release file set');
    assert.ok(hasLsp, 'current file set requires LSP');
    return releaseFiles(windows);
  }
  const version = receipt.release_version;
  if (version !== undefined) {
    const parts = /^v(\d+)\.(\d+)\./u.exec(version);
    assert.ok(parts && (+parts[1] < 2 || (+parts[1] === 2 && +parts[2] < 96)), 'missing release file set');
  }
  return releaseFiles(windows, 'fairyc.release-files/v1', hasLsp);
}
