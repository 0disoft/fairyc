import assert from 'node:assert/strict';
import test from 'node:test';
import { resolve } from 'node:path';
import { arm64SmokeMode } from './arm64-smoke.mjs';

test('ARM64 smoke separates native and emulated evidence', () => {
  const options = { target: 'aarch64-linux-gnu', platform: 'linux' };
  const native = arm64SmokeMode({ ...options, arch: 'arm64' });
  const emulated = arm64SmokeMode({ ...options, arch: 'x64', sysroot: resolve('sysroot') });
  assert.equal(native.schema, 'fairyc.release-arm64-preview-smoke/v1');
  assert.equal(native.coverage.native_run_workspace, 'passed');
  assert.equal(emulated.schema, 'fairyc.release-arm64-emulation-smoke/v1');
  assert.equal(emulated.platform, native.platform);
  assert.equal(emulated.host, 'linux/x64');
  assert.equal(emulated.coverage.native_run_workspace, 'not-run');
  assert.equal(emulated.coverage.aapcs64_register_and_stack_arguments, 'passed');
});

test('ARM64 smoke rejects mismatched hosts and keeps default smoke unchanged', () => {
  const options = { target: 'aarch64-linux-gnu', platform: 'linux', arch: 'x64' };
  const sysroot = resolve('sysroot');
  assert.throws(() => arm64SmokeMode(options), /requires an ARM64 host/u);
  assert.throws(() => arm64SmokeMode({ ...options, arch: 'arm64', sysroot }), /Linux AMD64/u);
  assert.throws(() => arm64SmokeMode({ ...options, sysroot: 'relative' }), /absolute ARM64 sysroot/u);
  assert.throws(() => arm64SmokeMode({ ...options, platform: 'win32', sysroot }), /requires a Linux host/u);
  assert.throws(() => arm64SmokeMode({ ...options, target: undefined, sysroot }), /explicit ARM64 preview/u);
  assert.equal(arm64SmokeMode({ platform: 'win32', arch: 'x64' }), undefined);
});

test('physical validation requires an explicit native host declaration', () => {
  const options = { target: 'aarch64-linux-gnu', platform: 'linux', arch: 'arm64' };
  assert.equal(arm64SmokeMode(options).physicalValidation, 'pending');
  assert.equal(arm64SmokeMode({ ...options, physicalHost: true }).physicalValidation, 'operator-confirmed');
  const qemu = { ...options, arch: 'x64', sysroot: resolve('sysroot') };
  assert.equal(arm64SmokeMode(qemu).physicalValidation, 'pending');
  for (const invalid of [qemu, { ...options, arch: 'x64' }, { ...options, target: undefined }]) {
    assert.throws(() => arm64SmokeMode({ ...invalid, physicalHost: true }), /physical-host/u);
  }
});
