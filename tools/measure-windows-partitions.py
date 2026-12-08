"""Compare repeated Windows release builds of a deterministic partitioned workspace."""

import argparse
import json
import os
from pathlib import Path
from statistics import median
import subprocess
import tempfile
import time


def invoke(args, root, env, expected=0):
    started = time.perf_counter()
    result = subprocess.run(args, cwd=root, env=env, capture_output=True, timeout=180)
    elapsed = time.perf_counter() - started
    if result.returncode != expected or result.stderr:
        raise RuntimeError((args, result.returncode, result.stdout.decode(errors='replace'), result.stderr.decode(errors='replace')))
    return round(elapsed, 3), result.stdout


def setup(root):
    (root / 'src').mkdir()
    (root / 'fairy.toml').write_text("""schema = "fairyc.manifest/v1"
[package]
uid = "bench.native.partitions"
name = "native-partitions"
version = "1.0.0"
language = "fairyc-language/20"
source = "src"
""", encoding='utf-8')
    (root / 'fairy.windows.json').write_text(json.dumps({
        'schema': 'fairyc.windows-build/v1', 'subsystem': 'console',
        'sources': ['bridge.c'], 'privateFunctions': ['main::decode'],
    }), encoding='utf-8')
    name = 'main::decode'.encode().hex()
    (root / 'bridge.c').write_text('#define FY_PROJECT_PRIVATE_BINDINGS\n#include "fy_project.h"\n'
                                  f'int32_t bridge(void) {{ return fy_private_fn_{name}(23); }}\n', encoding='utf-8')
    slot = 'pub fn i32 block(i32 input) { var i32 x = input;\n'
    for module in range(8):
        lines = [f'module p{module};']
        for index in range(16):
            lines += [f'fn i32 item{index}(i32 input) {{ var i32 x = input;']
            for step in range(32):
                lines += [f'x = (x * {3 + 2 * ((step + index + module) % 11)} + {step + index + module}) & 65535;']
            lines += ['return x;', '}']
        lines += [slot]
        for index in range(16):
            lines += [f'x = item{index}(x);']
        lines += ['return x;', '}']
        (root / 'src' / f'p{module}.fy').write_text('\n'.join(lines)+'\n', encoding='utf-8')
    src = ['module main;']
    src += [f'import p{x} as p{x};' for x in range(8)]
    src += ['unsafe extern C fn i32 bridge();', 'fn i32 decode(i32 input) { return input; }',
            'fn i32 main() { var i32 x = unsafe { bridge() };']
    src += [f'x = p{x}::block(x);' for x in range(8)]
    src += ['return x & 63;', '}']
    (root / 'src/main.fy').write_text('\n'.join(src)+'\n', encoding='utf-8')


def expected():
    x = 23
    for module in range(8):
        for index in range(16):
            for step in range(32):
                x = (x * (3 + 2 * ((step + index + module) % 11)) + step + index + module) & 65535
    return x & 63


def measure(options, root):
    setup(root)
    env = {**os.environ, 'LOCALAPPDATA': str(root / 'local-cache')}
    baseline = options.baseline.resolve(strict=True)
    modes = [('baseline', baseline), ('candidate', options.candidate.resolve(strict=True))]
    invoke([baseline, 'check'], root, env)
    image = root / 'build' / 'native-partitions.exe'
    flags = ['build', '--locked']
    if options.profile == 'release':
        flags += ['--release']
    times = {label: [] for label, _ in modes}
    warmup = {}
    baseline_output = None
    for label, path in modes:
        elapsed, output = invoke([path, *flags], root, env)
        if baseline_output is not None and baseline_output != output:
            raise RuntimeError('build observations differ')
        baseline_output = output
        invoke([image], root, env, expected=expected())
        warmup[label] = elapsed
        print(f'warmup {label} {elapsed}s', flush=True)
    for i in range(options.samples):
        for label, path in modes if i % 2 == 0 else reversed(modes):
            elapsed, output = invoke([path, *flags], root, env)
            if output != baseline_output:
                raise RuntimeError('build observations differ')
            invoke([image], root, env, expected=expected())
            times[label].append(elapsed)
            print(f'sample {i+1} {label} {elapsed}s', flush=True)
    return {
        'profile': options.profile,
        'warmup_seconds': warmup,
        'samples_seconds': times,
        'median_seconds': {label: median(series) for label, series in times.items()},
        'exit': expected(),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--baseline', type=Path, required=True)
    parser.add_argument('--candidate', type=Path, required=True)
    parser.add_argument('--samples', type=int, default=5)
    parser.add_argument('--profile', choices=['release', 'development'], default='release')
    options = parser.parse_args()
    if os.name != 'nt' or options.samples < 1:
        parser.error('this comparison requires Windows and a positive sample count')
    with tempfile.TemporaryDirectory(prefix='fairyc-windows-partitions-') as directory:
        print(json.dumps(measure(options, Path(directory)), indent=2))

if __name__ == '__main__':
    main()
