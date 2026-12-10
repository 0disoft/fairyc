import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { realpathSync } from 'node:fs';
import { join } from 'node:path';
import { checkReleaseDownloads, verifyPublishedAssets } from './release-downloads.mjs';

const args = process.argv.slice(2);
assert.ok(args.length === 0 || (args.length === 2 && args[0] === '--verify-assets' && args[1] !== ''),
  'usage: node tools/release-preflight.mjs [--verify-assets <download-directory>]');
checkReleaseDownloads();
console.log('PASS published release downloads');
if (args.length === 2) await verifyPublishedAssets(args[1]);
const repo = realpathSync(join(import.meta.dirname, '..'));
const options = {
  cwd: repo,
  env: { ...process.env, CGO_ENABLED: '0' },
  encoding: 'utf8',
  timeout: 300_000,
  maxBuffer: 4 * 1024 * 1024,
  windowsHide: true,
};

function go(args) {
  const result = spawnSync('go', args, options);
  if (result.error) throw result.error;
  if (result.status !== 0) {
    process.stderr.write(result.stdout);
    process.stderr.write(result.stderr);
    throw new Error(`go ${args.join(' ')} exited with ${result.status ?? result.signal}`);
  }
  return result.stdout;
}

process.stdout.write(go([
  'run', '-mod=readonly', './tools/candidate/fairyc-candidate-cli-embed',
  '--check', 'examples/lexer_candidate/src',
]));

const required = new Set([
  'TestStableExitCodeContract',
  'TestStableHelpInventoryOwnsTopLevelCommands',
  'TestStableConfigDiscoveryRemainsExactRootOnly',
  'TestDeclarativeFlagsInvocationContract',
  'TestStableBuildRejectsProgramDelimiter',
  'TestStableFormatCheck',
  'TestStableWorkspaceFormatCheck',
  'TestStableReviewBundleInvocation',
  'TestStableRunRejectsUnknownFlagBeforeDelimiter',
  'TestLinuxCLIHelp',
]);
const selection = `^(${[...required].join('|')})$`;
const events = go(['test', '-mod=readonly', '-count=1', '-timeout', '4m', '-json', './internal/cli', '-run', selection]);
for (const line of events.trimEnd().split('\n')) {
  const event = JSON.parse(line);
  if (event.Action === 'pass' && required.delete(event.Test)) {
    console.log('PASS ' + event.Test);
  }
}
assert.equal(required.size, 0, 'Required CLI preflight tests did not pass: ' + [...required].join(', '));
