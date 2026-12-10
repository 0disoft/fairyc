import assert from 'node:assert/strict';
import { isAbsolute } from 'node:path';

const arm64Target = 'aarch64-linux-gnu';

export function arm64SmokeMode({ target, platform, arch, sysroot }) {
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
