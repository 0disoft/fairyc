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
    parser.add_argument("--compare", action="store_true", help="pair SDK, scalar and matching raw SIMD")
    parser.add_argument("--size", type=int, help="byte count (multiple of four)")
    args = parser.parse_args()
    if args.compare and args.safe:
        parser.error("select --safe or --compare")
    limit = 262144
    size = args.size if args.size is not None else (4096 if args.safe or args.compare else limit)
    if not 16 <= size <= limit or size % 4:
        parser.error(f"expected a multiple of four in 16..{limit}")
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
        clock = root / "measure.c"
        clock.write_text(clock.read_text().replace("N = 262144", f"N = {size}"))
        main = root / "src/main.fy"
        body = main.read_text()
        variants = {"raw": body}
        raw_body = body
        if args.safe or args.compare:
            old = "        begin_case(3)\n        end_search(search(text, n))"
            if body.count(old) != 1:
                raise ValueError("missing search benchmark")
            setup = f"""        assert(n == {size})
        var buf: [{size}]u8 = [0 repeat {size}]
        for j in 0..n {{ buf[j] = text[j] }}
        begin_case(3)
        end_search(scan.find(view buf, 10))"""
            imports = "use std.search as scan\n"
            if size > 4096:
                imports += "use std.memory as memory\n"
                body = body.replace("main() -> i32 {", "measure() -> i32 fails u32 {") + """
main() -> i32 {
    status := measure() catch err { return 1 }
    return status
}
"""
                setup = """        var buf := try memory.aligned(n, 64)
        for j in 0..n { memory.write(edit buf, j, text[j]) }
        data := memory.bytes(view buf)
        begin_case(3)
        end_search(scan.find(data, 10))"""
            # Give every implementation the same three intervening warmup kernels.
            prepare, timed = setup.split("        begin_case(3)")
            body = body.replace("        begin_case(0)", prepare + "        begin_case(0)")
            variants = {"safe": imports + "\n" + body.replace(old, "        begin_case(3)" + timed)}
            if args.compare:
                body = raw_body
                start = body.index("        blocks := n - n % 128")
                end = body.index("        end := n - n % 32", start)
                variants["raw32"] = body[:start] + body[end:]
                variants["scalar"] = body[:start] + body[body.index("        for i < n {", end):]
        ref = root / "ref"
        subprocess.run(["gcc", "-std=c11", "-O3", str(root / "reference.c"), "-o", ref],
                       check=True, timeout=60)
        cases = {"memchr": lambda: reference(ref, "libc", size)}
        probe = subprocess.run([ref, "asm"], stdout=subprocess.DEVNULL, timeout=30)
        if probe.returncode != 77:
            probe.check_returncode()
            cases["avx2_asm_loop"] = lambda: reference(ref, "asm", size)
        for variant, program in variants.items():
            main.write_text(program)
            for backend in ("native", "c"):
                subprocess.run([compiler, "build", "--release", "--backend", backend],
                               cwd=root, stdout=subprocess.DEVNULL, check=True, timeout=180)
                name = f"{backend}_{variant}" if args.compare else backend
                path = root / name
                shutil.move(root / "build/native-bench", path)
                cases[name] = lambda path=path: sample(path, size)["newline"]
        samples = {name: [] for name in cases}
        order = list(cases)
        for i in range(args.samples+1):
            for name in order:
                ns = cases[name]()
                if i:
                    samples[name].append(ns)
            order = order[1:] + order[:1]
        print(json.dumps({
            "schema": "fairyc.search-benchmark/v1", "bytes": size, "safe": args.safe, "compare": args.compare, "position": args.position,
            "affinity": sorted(os.sched_getaffinity(0)),
            "compiler": subprocess.check_output([compiler, "--version"], text=True),
            "medianNs": {k: statistics.median(v) for k, v in samples.items()},
            "samplesNs": samples,
        }, indent=2))


if __name__ == "__main__":
    main()
