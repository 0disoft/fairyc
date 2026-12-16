"""Run paired Linux AMD64 samples with validated, in-process kernel timers."""

import argparse
import json
import os
from pathlib import Path
import platform
import shutil
import statistics
import subprocess
import tempfile

CASES = ("integer", "scale_f32", "copy", "newline", "vector_sum", "invert_gray", "branches")
BACKENDS = ("c", "native")


def sample(executable, expected_size=262144):
    output = subprocess.check_output([executable], text=True, timeout=30)
    lines = output.splitlines()
    if len(lines) != len(CASES):
        raise ValueError("incomplete benchmark output")
    times = {}
    for index, line in enumerate(lines):
        case, size, ns = map(int, line.split())
        if case != index or size != expected_size or ns <= 0:
            raise ValueError(f"invalid benchmark row: {line}")
        times[CASES[index]] = ns
    return times


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--compiler", default="fairyc")
    parser.add_argument("--samples", type=int, default=9)
    args = parser.parse_args()
    if not 3 <= args.samples <= 1000:
        parser.error("--samples must be between 3 and 1000")
    compiler = shutil.which(args.compiler)
    if not compiler:
        parser.error("compiler not found")
    compiler = str(Path(compiler).absolute())
    source = Path(__file__).resolve().parent
    data = {backend: {case: [] for case in CASES} for backend in BACKENDS}
    with tempfile.TemporaryDirectory(prefix="fairyc-bench-") as tmp:
        root = Path(tmp)
        for name in ("fairy.toml", "fairy.linux.json", "measure.c"):
            shutil.copyfile(source / name, root / name)
        shutil.copytree(source / "src", root / "src")
        for backend in BACKENDS:
            subprocess.run([compiler, "build", "--backend", backend, "--release"],
                           cwd=root, check=True, stdout=subprocess.DEVNULL, timeout=180)
            shutil.move(root / "build/native-bench", root / backend)
            sample(root / backend)
        for i in range(args.samples):
            for backend in BACKENDS[::1 if i % 2 == 0 else -1]:
                for case, ns in sample(root / backend).items():
                    data[backend][case].append(ns)
    print(json.dumps({
        "schema": "fairyc.native-benchmark/v1",
        "compiler": subprocess.check_output([compiler, "--version"], text=True, timeout=15).strip(),
        "machine": platform.machine(), "system": platform.system(),
        "affinity": sorted(os.sched_getaffinity(0)),
        "elements": 262144, "samples": args.samples, "warmups": 1,
        "medianNs": {b: {k: statistics.median(v) for k, v in rows.items()}
                     for b, rows in data.items()},
        "samplesNs": data,
    }, indent=2))


if __name__ == "__main__":
    main()
