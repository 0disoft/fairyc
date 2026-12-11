import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { createReadStream, lstatSync, realpathSync } from 'node:fs';
import { isAbsolute, join } from 'node:path';

// Compiler digests from the published archives, independently of the current download metadata.
const baselines = {
  'v0.39.0': {
    revision: 'f08bfdbc64378eb7de3378a2d11851bd709fa4fe',
    'linux/x64': '8f1f97e1149dca2225b24f10ffaf52835320a79d9a30f1f282ea4a62fe3ccfe4',
    'win32/x64': 'b709d8b0ab0ce399090a7f3468b95b88d0460c42bbae937ad33943b4451ec19a',
  },
  'v0.31.0': {
    revision: 'ceff56af9a4cb5f4dc87e194a6474c0e8e56ccf4',
    'linux/x64': '7b2361eb75425093850f4de98cd26491e8b37a57cd92c9a50c29f327006e3bc3',
    'win32/x64': '2007f29b1a28c4608969c28211b52be018bb3d89c732e5e88417af1f3e4c134b',
  },
};

export function upgradeBaselineEvidence(platform, version = 'v0.31.0') {
  assert.ok(platform === 'linux/x64' || platform === 'win32/x64', 'no upgrade baseline for ' + platform);
  assert.ok(Object.hasOwn(baselines, version), 'unknown upgrade baseline');
  const baseline = baselines[version];
  return { version, revision: baseline.revision, compiler_sha256: baseline[platform] };
}

export async function verifyUpgradeBaseline(directory, platform) {
  assert.ok(directory && isAbsolute(directory), '--upgrade-baseline requires an absolute installation directory');
  const choices = Object.keys(baselines).map(version => upgradeBaselineEvidence(platform, version));
  const compiler = join(realpathSync(directory), platform === 'win32/x64' ? 'fairyc.exe' : 'fairyc');
  assert.ok(lstatSync(compiler).isFile(), 'expected a regular baseline compiler file');
  const hash = createHash('sha256');
  for await (const bytes of createReadStream(compiler)) hash.update(bytes);
  const digest = hash.digest('hex');
  const evidence = choices.find(choice => choice.compiler_sha256 === digest);
  assert.ok(evidence, 'baseline compiler does not match a published v0.39.0 or v0.31.0 SHA-256');
  return { compiler, evidence };
}
