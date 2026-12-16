"""Compare newline search positions using the same clock and input."""
import argparse
import json
import os
from pathlib import Path
import shutil
import statistics
import subprocess
import tempfile

from run import sample


def reference(binary, mode, expected_size):
    rows = subprocess.check_output([binary, mode], text=True, timeout=30).splitlines()
    case, size, ns = map(int, rows[-1].split())
    if len(rows) != 4 or case != 3 or size != expected_size or ns <= 0:
        raise ValueError(rows)
    return ns


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--compiler", default="fairyc")
    parser.add_argument("--samples", type=int, default=21)
    parser.add_argument("--position", choices=("first", "middle", "last", "absent"), default="last")
    parser.add_argument("--safe", action="store_true", help="compare std.search on 4096-byte slices")
    args = parser.parse_args()
    size = 4096 if args.safe else 262144
    os.environ["FAIRYC_SEARCH_POSITION"] = args.position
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
        shutil.copyfile(src / "reference.c", root / "reference.c")
        if args.safe:
            clock = root / "measure.c"
            clock.write_text(clock.read_text().replace("N = 262144", "N = 4096"))
            main = root / "src/main.fy"
            body = main.read_text()
            old = "        begin_case(3)\n        end_search(search(text, n))"
            if body.count(old) != 1:
                raise ValueError("missing search benchmark")
            # Materialize the borrowed array outside the measured interval.
            body = body.replace(old, """        assert(n == 4096)
        var buf: [4096]u8 = [0 repeat 4096]
        for j in 0..n { buf[j] = text[j] }
        begin_case(3)
        end_search(scan.find(view buf, 10))""")
            main.write_text("use std.search as scan\n\n" + body)
        ref = root / "ref"
        subprocess.run(["gcc", "-std=c11", "-O3", str(root / "reference.c"), "-o", ref],
                       check=True, timeout=60)
        cases = {"memchr": lambda: reference(ref, "libc", size)}
        probe = subprocess.run([ref, "asm"], stdout=subprocess.DEVNULL, timeout=30)
        if probe.returncode != 77:
            probe.check_returncode()
            cases["avx2_asm_loop"] = lambda: reference(ref, "asm", size)
        for backend in ("native", "c"):
            subprocess.run([compiler, "build", "--release", "--backend", backend],
                           cwd=root, stdout=subprocess.DEVNULL, check=True, timeout=180)
            path = root / backend
            shutil.move(root / "build/native-bench", path)
            cases[backend] = lambda path=path: sample(path, size)["newline"]
        samples = {name: [] for name in cases}
        order = list(cases)
        for i in range(args.samples+1):
            for name in order:
                ns = cases[name]()
                if i:
                    samples[name].append(ns)
            order = order[1:] + order[:1]
        print(json.dumps({
            "schema": "fairyc.search-benchmark/v1", "bytes": size, "safe": args.safe, "position": args.position,
            "affinity": sorted(os.sched_getaffinity(0)),
            "compiler": subprocess.check_output([compiler, "--version"], text=True),
            "medianNs": {k: statistics.median(v) for k, v in samples.items()},
            "samplesNs": samples,
        }, indent=2))


if __name__ == "__main__":
    main()
