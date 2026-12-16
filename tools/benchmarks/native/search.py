"""Compare a final-byte newline hit using the same clock and input."""
import argparse
import json
import os
from pathlib import Path
import shutil
import statistics
import subprocess
import tempfile

from run import sample


def reference(binary, mode):
    rows = subprocess.check_output([binary, mode], text=True, timeout=30).splitlines()
    case, size, ns = map(int, rows[-1].split())
    if len(rows) != 4 or case != 3 or size != 262144 or ns <= 0:
        raise ValueError(rows)
    return ns


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--compiler", default="fairyc")
    parser.add_argument("--samples", type=int, default=21)
    args = parser.parse_args()
    if not 3 <= args.samples <= 1000:
        parser.error("expected 3 to 1000 samples")
    compiler = shutil.which(args.compiler)
    if not compiler:
        parser.error("compiler not found")
    compiler = os.path.abspath(compiler)
    src = Path(__file__).resolve().parent
    with tempfile.TemporaryDirectory(prefix="fairyc-search-") as tmp:
        root = Path(tmp)
        for name in ("fairy.toml", "fairy.linux.json", "measure.c"):
            shutil.copyfile(src / name, root / name)
        shutil.copytree(src / "src", root / "src")
        ref = root / "ref"
        subprocess.run(["gcc", "-std=c11", "-O3", str(src / "reference.c"), "-o", ref],
                       check=True, timeout=60)
        cases = {"memchr": lambda: reference(ref, "libc")}
        probe = subprocess.run([ref, "asm"], stdout=subprocess.DEVNULL, timeout=30)
        if probe.returncode != 77:
            probe.check_returncode()
            cases["avx2_asm_loop"] = lambda: reference(ref, "asm")
        for backend in ("native", "c"):
            subprocess.run([compiler, "build", "--release", "--backend", backend],
                           cwd=root, stdout=subprocess.DEVNULL, check=True, timeout=180)
            path = root / backend
            shutil.move(root / "build/native-bench", path)
            cases[backend] = lambda path=path: sample(path)["newline"]
        samples = {name: [] for name in cases}
        order = list(cases)
        for i in range(args.samples+1):
            for name in order:
                ns = cases[name]()
                if i:
                    samples[name].append(ns)
            order = order[1:] + order[:1]
        print(json.dumps({
            "schema": "fairyc.search-benchmark/v1", "bytes": 262144,
            "affinity": sorted(os.sched_getaffinity(0)),
            "compiler": subprocess.check_output([compiler, "--version"], text=True),
            "medianNs": {k: statistics.median(v) for k, v in samples.items()},
            "samplesNs": samples,
        }, indent=2))


if __name__ == "__main__":
    main()
