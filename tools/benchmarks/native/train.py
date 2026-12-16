"""Train an explicitly selected trusted x86-64 workspace and compare PGO."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import statistics
import subprocess
import time


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--compiler", default="fairyc")
    parser.add_argument("--plan", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--verify", action="store_true", help="check an existing training run without building")
    args = parser.parse_args()
    compiler = shutil.which(args.compiler)
    plan = json.loads(args.plan.read_text())
    runs = plan["runs"]
    if not compiler or not (isinstance(runs, list) and 1 <= len(runs) <= 64):
        parser.error("expected compiler and 1..64 training runs")
    if not all(isinstance(r, list) and all(isinstance(x, str) for x in r) for r in runs):
        parser.error("each run must be an argument list")
    exe = Path("build") / plan["program"]
    if exe.parent != Path("build") or exe.name in (".", ".."):
        parser.error("expected a build output name")
    dest = args.output
    if dest.is_absolute() or ".." in dest.parts:
        parser.error("use a new workspace-relative directory")

    profile = dest / "train.profdata"
    raw = [dest / f"{i}.profraw" for i in range(len(runs))]
    codes = plan.get("exitCodes", [0] * len(runs))
    if len(codes) != len(runs) or not all(type(c) is int and 0 <= c <= 255 for c in codes):
        parser.error("expected one exit code per run")

    def cli(*argv):
        return subprocess.check_output([compiler, *argv], timeout=180, text=True)

    floors = plan.get("dispatchMinBytes", [])
    if (not isinstance(floors, list) or len(floors) > 8 or
            any(type(x) is not int or not 1 <= x <= 2**30 for x in floors)):
        parser.error("expected up to eight positive dispatch floors (at most 1 GiB)")

    def digest(path):
        return hashlib.sha256(path.read_bytes()).hexdigest()

    def identity():
        inputs = {}
        for directory, children, files in os.walk("."):
            children[:] = sorted(d for d in children if d not in (".git", "build")
                                 and Path(directory, d) != dest)
            for name in sorted(files):
                path = Path(directory, name)
                if name.startswith("fairy.") or path.suffix in (".fy", ".c", ".h", ".S"):
                    inputs[str(path)] = digest(path)
        cpu = [line for line in Path("/proc/cpuinfo").read_text().splitlines()
               if line.startswith(("model name", "flags", "microcode"))]
        return {"compiler": cli("--version"), "compilerSHA256": digest(Path(compiler)),
                "sources": inputs, "cpu": sorted(set(cpu)),
                "planSHA256": hashlib.sha256(json.dumps(plan, sort_keys=True).encode()).hexdigest()}

    original = identity()
    if args.verify:
        report = json.loads((dest / "report.json").read_text())
        current = dict(original, profileSHA256=digest(profile), schema="fairyc.training/v1")
        changed = [k for k in current if current[k] != report.get(k)]
        if changed:
            parser.error("training inputs changed: " + ", ".join(changed))
        print("training inputs match")
        return
    dest.mkdir(mode=0o700)
    dispatch = []

    def build(*options):
        cli("build", "--release", "--backend", "native", *dispatch, *options)

    def execute(train=False):
        elapsed = []
        for i, argv in enumerate(runs):
            env = os.environ.copy()
            if train:
                env["LLVM_PROFILE_FILE"] = str(raw[i].absolute())
            start = time.perf_counter_ns()
            result = subprocess.run([exe, *argv], env=env, timeout=60,
                                    stdout=subprocess.DEVNULL, stdin=subprocess.DEVNULL)
            elapsed.append(time.perf_counter_ns() - start)
            if result.returncode != codes[i]:
                raise RuntimeError(f"run {i} exited with {result.returncode}")
        return elapsed

    build()
    before = [execute() for _ in range(5)]
    medians = {0: statistics.median(map(sum, before))}
    for floor in dict.fromkeys(floors):
        dispatch = ["--dispatch-min", str(floor)]
        build()
        medians[floor] = statistics.median(sum(execute()) for _ in range(5))
    best = min(medians, key=medians.get)
    if medians[best] >= medians[0] * 0.97:
        best = 0
    dispatch = ["--dispatch-min", str(best)] if best else []
    build("--pgo-generate")
    execute(True)
    cli("profile", "merge", *map(str, raw), "--output", str(profile))
    summary = cli("profile", "inspect", str(profile))
    build("--pgo-use", str(profile))
    after = [execute() for _ in range(5)]
    if original != identity():
        raise RuntimeError("training inputs changed during measurement")
    report = {"schema": "fairyc.training/v1", **original,
              "profileSHA256": digest(profile), "dispatchMedianNs": medians,
              "dispatchMinBytes": best, "buildOptions": [*dispatch, "--pgo-use", str(profile)],
              "summary": summary, "baselineNs": before, "trainedNs": after,
              "baselineMedianNs": statistics.median(map(sum, before)),
              "trainedMedianNs": statistics.median(map(sum, after))}
    (dest / "report.json").write_text(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
