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
    dest.mkdir(mode=0o700)
    profile = dest / "train.profdata"
    raw = [dest / f"{i}.profraw" for i in range(len(runs))]
    codes = plan.get("exitCodes", [0] * len(runs))
    if len(codes) != len(runs) or not all(type(c) is int and 0 <= c <= 255 for c in codes):
        parser.error("expected one exit code per run")

    def cli(*argv):
        return subprocess.check_output([compiler, *argv], timeout=180, text=True)

    def build(*options):
        cli("build", "--release", "--backend", "native", *options)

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
    build("--pgo-generate")
    execute(True)
    cli("profile", "merge", *map(str, raw), "--output", str(profile))
    summary = cli("profile", "inspect", str(profile))
    build("--pgo-use", str(profile))
    after = [execute() for _ in range(5)]
    report = {"schema": "fairyc.training/v1", "compiler": cli("--version"),
              "profileSHA256": hashlib.sha256(profile.read_bytes()).hexdigest(),
              "planSHA256": hashlib.sha256(json.dumps(plan, sort_keys=True).encode()).hexdigest(),
              "summary": summary, "baselineNs": before, "trainedNs": after,
              "baselineMedianNs": statistics.median(map(sum, before)),
              "trainedMedianNs": statistics.median(map(sum, after))}
    (dest / "report.json").write_text(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
