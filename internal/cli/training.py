"""Train an explicitly selected trusted x86-64 workspace and compare PGO."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import shlex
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
    if not isinstance(plan.get("program"), str) or plan["program"] in ("", ".", "..") or "/" in plan["program"]:
        parser.error("expected a program basename")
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

    evaluation = plan.get("evaluationRuns", runs)
    expected = plan.get("evaluationExitCodes", codes if "evaluationRuns" not in plan else [0] * len(evaluation))
    if (not isinstance(evaluation, list) or not 1 <= len(evaluation) <= 64
            or not all(isinstance(r, list) and all(isinstance(x, str) for x in r) for r in evaluation)
            or not isinstance(expected, list) or len(expected) != len(evaluation)
            or not all(type(x) is int and 0 <= x <= 255 for x in expected)):
        parser.error("invalid evaluation runs or exit codes")

    def cli(*argv):
        return subprocess.check_output([compiler, *argv], timeout=180, text=True)

    floors = plan.get("dispatchMinBytes", [])
    if (not isinstance(floors, list) or len(floors) > 8 or
            any(type(x) is not int or not 1 <= x <= 2**30 for x in floors)):
        parser.error("expected up to eight positive dispatch floors (at most 1 GiB)")

    def digest(path):
        return hashlib.sha256(path.read_bytes()).hexdigest()

    def legacy_identity():
        inputs = {}
        for directory, children, files in os.walk("."):
            children[:] = sorted(d for d in children if d not in (".git", "build")
                                 and Path(directory, d) != dest)
            for name in sorted(files):
                path = Path(directory, name)
                if name.startswith("fairy.") or path.suffix in (".fy", ".c", ".h", ".S"):
                    inputs[str(path)] = digest(path)
        clang = shutil.which("clang")
        manifest = Path("fairy.linux.json")
        if manifest.exists():
            for name in json.loads(manifest.read_text()).get("sources", []):
                source = Path(name)
                if not source.is_file() or source.is_absolute() or ".." in source.parts or name.startswith("-"):
                    parser.error("expected local C source")
                deps = subprocess.check_output([clang, "-std=c11", "-O3", "-march=x86-64",
                        "-I", ".", "-M", "-MT", "input", name], text=True, timeout=30)
                for dep in shlex.split(deps.partition(":")[2].replace(chr(92) + chr(10), " ")):
                    inputs[dep] = digest(Path(dep))
        for item in plan.get("dependencies", []):
            inputs[item] = digest(Path(item))
        cpu = [line for line in Path("/proc/cpuinfo").read_text().splitlines()
               if line.startswith(("model name", "flags", "microcode"))]
        return {"target": "x86_64-linux-gnu", "clang": digest(Path(clang)),
                "compiler": cli("--version"), "compilerSHA256": digest(Path(compiler)),
                "sources": inputs, "cpu": sorted(set(cpu)),
                "planSHA256": hashlib.sha256(json.dumps(plan, sort_keys=True).encode()).hexdigest()}

    functions = plan.get("functionFloors", {})
    if not isinstance(functions, dict) or len(functions) > 16:
        parser.error("expected at most 16 auto functions")
    for name, values in functions.items():
        if (not name or not isinstance(values, list) or not 1 <= len(values) <= 8
                or any(type(v) is not int or not 1 <= v <= 2**30 for v in values)):
            parser.error("invalid function floor candidates")
    plan_file = dest / "plan.json"
    canonical_plan = json.dumps(plan, sort_keys=True)

    def identity():
        return json.loads(cli("profile", "inputs", str(plan_file)))

    if args.verify:
        report = json.loads((dest / "report.json").read_text())
        schema = report.get("schema")
        if schema == "fairyc.training/v1":
            original = legacy_identity()
        elif schema == "fairyc.training/v2":
            original = identity()
            if original["planSHA256"] != hashlib.sha256(canonical_plan.encode()).hexdigest():
                parser.error("training inputs changed: planSHA256")
        else:
            parser.error("unknown training schema")
        current = dict(original, profileSHA256=digest(profile), schema=schema)
        changed = [k for k in current if current[k] != report.get(k)]
        if changed:
            parser.error("training inputs changed: " + ", ".join(changed))
        print("training inputs match")
        return
    dest.mkdir(mode=0o700)
    plan_file.write_text(canonical_plan)
    original = identity()
    dispatch = []

    def build(*options):
        cli("build", "--release", "--backend", "native", *dispatch, *options)

    def execute(train=False, evaluate=False, program=None):
        elapsed = []
        for i, argv in enumerate(evaluation if evaluate else runs):
            env = os.environ.copy()
            if train:
                env["LLVM_PROFILE_FILE"] = str(raw[i].absolute())
            start = time.perf_counter_ns()
            # The baseline copy must see the same argv[0] as the trained binary.
            result = subprocess.run([exe, *argv], executable=program, env=env, timeout=60,
                                    stdout=subprocess.DEVNULL, stdin=subprocess.DEVNULL)
            elapsed.append(time.perf_counter_ns() - start)
            if result.returncode != (expected if evaluate else codes)[i]:
                raise RuntimeError(f"run {i} exited with {result.returncode}")
        return elapsed

    build()
    before = [execute() for _ in range(5)]
    baseline = shutil.copy2(exe, dest / "baseline")
    medians = {0: statistics.median(map(sum, before))}
    for floor in dict.fromkeys(floors):
        dispatch = ["--dispatch-min", str(floor)]
        build()
        medians[floor] = statistics.median(sum(execute()) for _ in range(5))
    best = min(medians, key=medians.get)
    if medians[best] >= medians[0] * 0.97:
        best = 0
    dispatch = ["--dispatch-min", str(best)] if best else []
    global_options = dispatch
    chosen, measurements = {}, {}
    last = medians[best]
    for name, candidates in sorted(functions.items()):
        samples = {}
        for candidate in dict.fromkeys(candidates):
            dispatch = global_options + ["--dispatch-map", json.dumps({**chosen, name: candidate})]
            build()
            samples[candidate] = statistics.median(sum(execute()) for _ in range(5))
        pick = min(samples, key=samples.get)
        if samples[pick] < last * 0.97:
            chosen[name] = pick
            last = samples[pick]
        measurements[name] = samples
    dispatch = global_options + (["--dispatch-map", json.dumps(chosen)] if chosen else [])
    build("--pgo-generate")
    execute(True)
    cli("profile", "merge", *map(str, raw), "--output", str(profile))
    summary = cli("profile", "inspect", str(profile))
    build("--pgo-use", str(profile))
    after = [execute() for _ in range(5)]
    validation, measured = [], []
    for index in range(7):
        order = [(baseline, validation), (exe, measured)]
        for program, samples in (order if index % 2 == 0 else reversed(order)):
            samples.append(execute(evaluate=True, program=program))
    baseline.unlink()
    if original != identity():
        raise RuntimeError("training inputs changed during measurement")
    report = {"schema": "fairyc.training/v2", **original,
              "profileSHA256": digest(profile), "dispatchMedianNs": medians,
              "functionFloors": chosen, "functionMediansNs": measurements,
              "dispatchMinBytes": best, "buildOptions": [*dispatch, "--pgo-use", str(profile)],
              "summary": summary, "baselineNs": before, "trainedNs": after,
              "baselineMedianNs": statistics.median(map(sum, before)),
              "trainedMedianNs": statistics.median(map(sum, after))}
    ratios = [sum(t) / max(1, sum(b)) for t, b in zip(measured, validation)]
    middle = statistics.median(ratios)
    mad = statistics.median(abs(x - middle) for x in ratios)
    report.update(evaluationBaselineNs=validation, evaluationTrainedNs=measured,
                  heldOut="evaluationRuns" in plan, medianRatio=middle, ratioMAD=mad,
                  applyProfile=middle <= 0.95 and mad <= 0.05 and sum(x < 1 for x in ratios) >= 6)
    (dest / "report.json").write_text(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
