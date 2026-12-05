import assert from 'node:assert/strict';

const tagPattern = /^v(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$/u;

export function distributionLinkerFlags(version) {
  const stripped = '-ldflags=-s -w';
  if (version === undefined) return stripped;

  const match = typeof version === 'string' && version.length <= 128 && tagPattern.exec(version);
  assert.ok(match && match[0] === version && !match[1]?.split('.').some(identifier => /^0\d+$/u.test(identifier)),
    'expected a release tag such as v0.2.0 or v0.2.0-preview.1');
  return `${stripped} -X github.com/0disoft/fairyc/internal/releaseidentity.Version=${version}`;
}
