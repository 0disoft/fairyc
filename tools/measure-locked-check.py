"""Compare fresh locked-check processes on a deterministic multi-package workspace."""

import argparse
import json
from pathlib import Path
from statistics import median
import subprocess
import tempfile
import time


def fixture(root, small=False):
    packages = 1 if small else 8
    functions = 4 if small else 64
    workspace = [
        'schema = "fairyc.manifest/v1"',
        '[package]',
        'uid = "bench.cache.app"',
        'name = "app"',
        'version = "1.0.0"',
        'language = "fairyc-language/21"',
        'source = "src"',
        '[workspace]',
        'members = [' + ', '.join(f'"packages/p{i}"' for i in range(packages)) + ']',
    ]
    imports = []
    for i in range(packages):
        name = f'p{i}'
        member = root / 'packages' / name
        workspace.extend([
            f'[dependencies.{name}]', f'path = "packages/{name}"',
            'version = "1.0.0"', 'features = []',
        ])
        (member / 'src').mkdir(parents=True)
        (member / 'fairy.toml').write_text(
            '\n'.join(workspace[:7]).replace('bench.cache.app', f'bench.cache.{name}').replace('"app"', f'"{name}"') + '\n',
            encoding='utf-8',
        )
        source = f'module {name};\n'
        source += ''.join(f'fn i32 f{j}() {{ return {j}; }}\n' for j in range(functions))
        source += 'pub fn i32 value() { return f0(); }\n'
        (member / 'src' / f'{name}.fy').write_text(source, encoding='utf-8')
        imports.append(f'import {name} as {name};')
    (root / 'src').mkdir()
    (root / 'src/main.fy').write_text(
        'module main;\n' + '\n'.join(imports) + '\nfn i32 main() { return '
        + ' + '.join(f'p{i}::value()' for i in range(packages)) + '; }\n',
        encoding='utf-8',
    )
    (root / 'fairy.toml').write_text('\n'.join(workspace) + '\n', encoding='utf-8')


def invoke(compiler, workspace, *flags):
    start = time.perf_counter_ns()
    command = 'check' if flags else 'lock'
    result = subprocess.run([compiler, command, *flags], cwd=workspace, capture_output=True, timeout=90)
    elapsed = (time.perf_counter_ns() - start) / 1_000_000
    if result.returncode or result.stderr:
        raise RuntimeError(f'{flags}: {result.returncode}: {result.stderr!r}')
    return elapsed, result.stdout


def measure(compilers, root, samples, scenario, json_output, small):
    modes = {
        'plain': ['--locked'],
        'cache': ['--locked', '--cache'],
    }
    if json_output:
        for flags in modes.values():
            flags.append('--json')
    runs = []
    locks = {}
    for label, compiler in compilers.items():
        workspace = root / label
        fixture(workspace, small)
        initial_lock, _ = invoke(compiler, workspace)
        for flags in modes.values():
            invoke(compiler, workspace, *flags)
        runs.append((label, compiler, workspace))
        locks[label] = [round(initial_lock, 3)]
    initial = (runs[0][2] / 'packages/p0/src/p0.fy').read_text(encoding='utf-8')
    timings = {label: {mode: [] for mode in modes} for label in compilers}
    for sample in range(samples):
        outputs = set()
        order = tuple(modes) if sample % 2 == 0 else tuple(reversed(modes))
        run_order = runs if sample % 2 == 0 else reversed(runs)
        for label, compiler, workspace in run_order:
            provider = workspace / 'packages/p0/src/p0.fy'
            if scenario == 'private':
                provider.write_text(initial.replace('return 0;', f'return {1000 + sample};', 1), encoding='utf-8')
            elif scenario == 'public':
                provider.write_text(initial + f'pub fn i32 extra{sample}() {{ return 0; }}\n', encoding='utf-8')
            if scenario != 'unchanged':
                elapsed, _ = invoke(compiler, workspace)
                locks[label].append(round(elapsed, 3))
            for mode in order:
                elapsed, output = invoke(compiler, workspace, *modes[mode])
                outputs.add(output)
                timings[label][mode].append(round(elapsed, 3))
        if len(outputs) != 1:
            raise RuntimeError(f'{scenario} sample {sample}: locked check outputs differ')
    return {
        label: {
            'initial_lock_ms': locks[label][0],
            'edit_locks_ms': locks[label][1:],
            'samples_ms': samples_by_mode,
            'median_ms': {mode: round(median(values), 3) for mode, values in samples_by_mode.items()},
        }
        for label, samples_by_mode in timings.items()
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--fairyc', type=Path, required=True)
    parser.add_argument('--baseline', type=Path, help='interleave checks of a pre-change compiler')
    parser.add_argument('--samples', type=int, default=11)
    parser.add_argument('--json', action='store_true', help='compare versioned JSON output')
    parser.add_argument('--small', action='store_true', help='use one dependency with four private functions')
    parser.add_argument('--fixture', type=Path, help='write only the workspace to a new directory for profiling')
    args = parser.parse_args()
    if args.samples < 1:
        parser.error('--samples must be positive')
    if args.fixture:
        args.fixture.mkdir()
        fixture(args.fixture, args.small)
        return
    compilers = {'candidate': args.fairyc.resolve(strict=True)}
    if args.baseline:
        compilers['baseline'] = args.baseline.resolve(strict=True)
    result = {}
    for scenario in ('unchanged', 'private', 'public'):
        with tempfile.TemporaryDirectory(prefix='fairyc-check-bench-') as directory:
            result[scenario] = measure(compilers, Path(directory), args.samples, scenario, args.json, args.small)
    print(json.dumps(result, indent=2))


if __name__ == '__main__':
    main()
