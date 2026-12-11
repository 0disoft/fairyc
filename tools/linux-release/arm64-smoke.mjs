import assert from 'node:assert/strict';
import { isAbsolute } from 'node:path';

const arm64Target = 'aarch64-linux-gnu';

// Package origin and test environment are independent. A cross-built
// archive may later be checked on a physical ARM64 machine.
export function arm64Packaging(host) {
  assert.ok(host === 'linux/amd64' || host === 'linux/arm64', 'invalid ARM64 packaging host');
  const cross = host === 'linux/amd64';
  return { host, mode: cross ? 'cross' : 'native', execution: cross ? 'not-run' : 'identity-and-lsp' };
}

export function verifyArm64Packaging(receipt) {
  const packaging = receipt.packaging;
  if (packaging === undefined) return undefined; // Legacy v1 cannot establish build origin.
  assert.deepEqual(packaging, arm64Packaging(packaging.host), 'inconsistent ARM64 packaging evidence');
  assert.equal(receipt.lsp_protocol, packaging.mode === 'cross' ? 'not-run' : 'passed', 'ARM64 packaging LSP mismatch');
  return packaging;
}

export function arm64SmokeMode({ target, platform, arch, sysroot, physicalHost = false }) {
  if (physicalHost) {
    assert.ok(target === arm64Target && platform === 'linux' && arch === 'arm64' && sysroot === undefined,
      '--physical-host requires a native Linux ARM64 check without QEMU');
  }
  if (sysroot === undefined && target !== arm64Target) return undefined;
  assert.equal(target, arm64Target, 'QEMU smoke requires the explicit ARM64 preview target');
  assert.equal(platform, 'linux', 'ARM64 preview smoke requires a Linux host');
  const emulated = sysroot !== undefined;
  if (emulated) {
    assert.ok(arch === 'x64' && isAbsolute(sysroot), 'QEMU smoke requires Linux AMD64 and an absolute ARM64 sysroot');
  } else {
    assert.equal(arch, 'arm64', 'ARM64 preview smoke requires an ARM64 host or an explicit --qemu-sysroot');
  }
  return {
    emulated,
    physicalValidation: physicalHost ? 'operator-confirmed' : 'pending',
    schema: emulated ? 'fairyc.release-arm64-emulation-smoke/v1' : 'fairyc.release-arm64-preview-smoke/v1',
    host: `${platform}/${arch}`,
    platform: 'linux/arm64',
    coverage: {
      lsp_initialize: 'passed',
      locked_app_build_and_execution: 'passed',
      native_run_workspace: emulated ? 'not-run' : 'passed',
      static_c11_consumer: 'passed',
      cmake_c11_consumer: 'passed',
      cmake_cxx23_consumer: 'passed',
      aapcs64_register_and_stack_arguments: 'passed',
    },
  };
}
