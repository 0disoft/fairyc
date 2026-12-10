import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { createReadStream, lstatSync, realpathSync } from 'node:fs';
import { isAbsolute, join } from 'node:path';

const version = 'v0.31.0';
const revision = 'ceff56af9a4cb5f4dc87e194a6474c0e8e56ccf4';
// Compiler entries from SHA256SUMS.txt in the published v0.31.0 archives.
const compilers = {
  'linux/x64': {
    name: 'fairyc',
    sha256: '7b2361eb75425093850f4de98cd26491e8b37a57cd92c9a50c29f327006e3bc3',
  },
  'win32/x64': {
    name: 'fairyc.exe',
    sha256: '2007f29b1a28c4608969c28211b52be018bb3d89c732e5e88417af1f3e4c134b',
  },
};

export function upgradeBaselineEvidence(platform) {
  const compiler = compilers[platform];
  assert.ok(Object.hasOwn(compilers, platform), 'no upgrade baseline for ' + platform);
  return { version, revision, compiler_sha256: compiler.sha256 };
}

export async function verifyUpgradeBaseline(directory, platform) {
  assert.ok(directory && isAbsolute(directory), '--upgrade-baseline requires an absolute v0.31.0 installation directory');
  const evidence = upgradeBaselineEvidence(platform);
  const compiler = join(realpathSync(directory), compilers[platform].name);
  assert.ok(lstatSync(compiler).isFile(), 'expected a regular baseline compiler file');
  const hash = createHash('sha256');
  for await (const bytes of createReadStream(compiler)) hash.update(bytes);
  assert.equal(hash.digest('hex'), evidence.compiler_sha256, 'baseline compiler does not match the published v0.31.0 SHA-256');
  return { compiler, evidence };
}
