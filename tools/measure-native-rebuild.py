"""Compare cold, unchanged, body-edit and public API-edit builds."""

import argparse
from functools import partial
import hashlib
import json
import os
from pathlib import Path
import shutil
from statistics import median
import subprocess
import sys
import tempfile
import time


ROOT = Path(__file__).resolve().parents[1]
STAGES = ("cold", "unchanged", "body_edit", "public_api_edit")
MODULES, ITEMS, STEPS = 12, 18, 12


def replace(path, old, new):
    contents = path.read_text(encoding="utf-8")
    if old not in contents:
        raise RuntimeError(f"benchmark edit anchor missing in {path}: {old!r}")
    path.write_text(contents.replace(old, new), encoding="utf-8", newline="\n")


def file_search(root, stage):
    fixture = ROOT / "examples" / "file_search"
    search = root / "src/search.fy"
    if stage == "cold":
        shutil.copytree(fixture / "src", root / "src")
        for name in ("fairy.toml", "fairy.lock", "sample.txt"):
            shutil.copyfile(fixture / name, root / name)
    elif stage == "body_edit":
        replace(search, "5] needle = [101, 114, 114, 111, 114]", "5] needle = [114, 101, 116, 114, 121]")
    elif stage == "public_api_edit":
        # Count one preexisting match in addition to the one in the sample.
        replace(search, "fn Scan start()", "fn Scan start(usize prior_matches)")
        replace(search, ".matches=0", ".matches=prior_matches")
        replace(root / "src/main.fy", "search::start()", "search::start(1)")
    matches = 1 if stage == "body_edit" else 2
    return "file-search", ["sample.txt"], 0, f"lines=4 matches={matches}\n".encode()


def multi_module(root, stage, *, extra_steps=0):
    if stage == "cold":
        (root / "src").mkdir(parents=True)
        (root / "fairy.toml").write_text("""schema = "fairyc.manifest/v1"
[package]
uid = "bench.native.rebuild"
name = "native-rebuild"
version = "1.0.0"
language = "fairyc-language/20"
source = "src"
""", encoding="utf-8", newline="\n")
        for module in range(MODULES):
            lines = [f"module p{module};"]
            for item in range(ITEMS):
                lines.append(f"fn i32 item{item}(i32 input) {{ var i32 x = input;")
                for step in range(STEPS):
                    multiplier = 3 + 2 * ((step + item + module) % 11)
                    lines.append(f"x = (x * {multiplier} + {step + item + module}) & 65535;")
                lines.append("return x; }")
            lines.append("pub fn i32 block(i32 input) { var i32 x = input;")
            lines.extend(f"x = item{item}(x);" for item in range(ITEMS))
            lines.append("return x; }")
            (root / f"src/p{module}.fy").write_text("\n".join(lines) + "\n", encoding="utf-8", newline="\n")
        main = ["module main;", *(f"import p{m} as p{m};" for m in range(MODULES)),
                "fn i32 main() { var i32 x = 23;",
                *(f"x = p{m}::block(x);" for m in range(MODULES)), "return x & 127; }"]
        (root / "src/main.fy").write_text("\n".join(main) + "\n", encoding="utf-8", newline="\n")
    elif stage == "body_edit":
        edited = "\n".join(["x = (x * 3 + 17) & 65535;"] * (1 + extra_steps))
        replace(root / "src/p0.fy", "x = (x * 3 + 0) & 65535;", edited)
    elif stage == "public_api_edit":
        replace(root / "src/p0.fy", "pub fn i32 block(i32 input) { var i32 x = input;",
                "pub fn i32 block(i32 input, i32 salt) { var i32 x = input + salt;")
        replace(root / "src/main.fy", "p0::block(x)", "p0::block(x, 7)")
    x = 30 if stage == "public_api_edit" else 23
    for module in range(MODULES):
        for item in range(ITEMS):
            for step in range(STEPS):
                offset = step + item + module
                if module == item == step == 0 and stage in ("body_edit", "public_api_edit"):
                    for _ in range(extra_steps):
                        x = (x * 3 + 17) & 65535
                    offset = 17
                x = (x * (3 + 2 * ((step + item + module) % 11)) + offset) & 65535
    return "native-rebuild", [], x & 127, b""


def brownie(snapshot, root, stage):
    release = root / "src/cli_release.fy"
    if stage == "cold":
        for name in ("src", "native"):
            shutil.copytree(snapshot / name, root / name)
        for name in ("fairy.toml", "fairy.lock", "fairy.linux.json", "fairy.windows.json"):
            shutil.copyfile(snapshot / name, root / name)
    elif stage == "body_edit":
        replace(release, 'return b"0.44.0";', 'return b"0.44.1";')
    elif stage == "public_api_edit":
        replace(release, 'version(){return b"0.44.1";}',
                'version(bool preview){discard preview; return b"0.44.2";}')
        replace(root / "src/ir_inspect.fy", "release::version()", "release::version(true)")
    version = {"body_edit": "0.44.1", "public_api_edit": "0.44.2"}.get(stage, "0.44.0")
    return "browniec", ["inspect", "--release", "--json"], 0, {"schema": "browniec.release/v1", "version": version}


def run(command, root, environment):
    return subprocess.run(command, cwd=root, env=environment, capture_output=True, timeout=900)


def measure(root, binary, label, workload, sample, check_existing_lock, *, baseline_timings=False, development=False):
    collect_timings = label == "candidate" or baseline_timings
    env = {**os.environ, "LOCALAPPDATA": str(root / "cache"), "XDG_CACHE_HOME": str(root / "cache")}
    workspace = root / "workspace"
    rows = []
    for stage in STAGES:
        exe, arguments, status, output = workload(workspace, stage)
        if stage in ("body_edit", "public_api_edit") or (stage == "cold" and not check_existing_lock):
            check = run([binary, "check"], workspace, env)
            if check.returncode or check.stderr:
                raise RuntimeError(f"check {stage}: {check.stderr!r}")
        flags = ["build", "--locked"] if development else ["build", "--release", "--locked"]
        if exe == "browniec":
            flags += ["--compile-timeout-seconds", "600", "--link-timeout-seconds", "120"]
        if collect_timings:
            flags.append("--timings")
        started = time.perf_counter()
        build = run([binary, *flags], workspace, env)
        elapsed = time.perf_counter() - started
        if build.returncode or not build.stdout.startswith(b"built: "):
            raise RuntimeError(f"build {label} {stage}: {build.stdout!r} {build.stderr!r}")
        if collect_timings:
            timing = json.loads(build.stderr)
            if timing.get("schema") != "fairyc.native-build-timings/v1":
                raise RuntimeError(f"unexpected timings: {timing}")
        else:
            if build.stderr:
                raise RuntimeError(f"unexpected stderr: {build.stderr!r}")
            timing = None
        image = workspace / "build" / (exe + (".exe" if os.name == "nt" else ""))
        outcome = run([image, *arguments], workspace, env)
        observed = outcome.stdout.replace(b"\r\n", b"\n")
        matches = observed == output
        if isinstance(output, dict) and outcome.returncode == status and not outcome.stderr:
            report = json.loads(observed)
            matches = all(report.get(key) == value for key, value in output.items())
        if outcome.returncode != status or outcome.stderr or not matches:
            raise RuntimeError(f"{label} {stage} executable: {outcome.returncode} {observed!r} {outcome.stderr!r}; expected {status} {output!r}")
        rows.append({"sample": sample, "stage": stage, "seconds": round(elapsed, 6), "timings": timing,
                     "stdout_sha256": hashlib.sha256(observed).hexdigest()})
        if exe == "browniec":
            print(f"{label} {stage}: {elapsed:.3f}s", file=sys.stderr, flush=True)
    if rows[0]["stdout_sha256"] != rows[1]["stdout_sha256"]:
        raise RuntimeError(f"{label}: unchanged rebuild produced different stdout")
    return rows


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--baseline", type=Path)
    parser.add_argument("--candidate", required=True, type=Path)
    parser.add_argument("--samples", type=int, default=3)
    scenario = parser.add_mutually_exclusive_group()
    scenario.add_argument("--development-file-search", action="store_true",
                          help="compare locked development builds of the file search example with timings")
    scenario.add_argument("--development-multi-module", action="store_true",
                          help="compare locked development builds across 12 modules with timings")
    scenario.add_argument("--partition-growth", action="store_true",
                          help="grow one function by 24 operations and collect --timings from both compilers")
    scenario.add_argument("--brownie-snapshot", type=Path, help="only measure a clean Brownie C 5ed5d651 export")
    options = parser.parse_args()
    if options.samples < 1:
        parser.error("--samples must be positive")
    if not options.baseline and not options.brownie_snapshot:
        parser.error("--baseline is required for the built-in workspaces")
    compilers = [("candidate", options.candidate.resolve(strict=True))]
    if options.baseline:
        compilers.insert(0, ("baseline", options.baseline.resolve(strict=True)))
    result = {}
    workloads = (("file_search", file_search), ("multi_module", multi_module))
    if options.development_file_search:
        workloads = (("file_search", file_search),)
    if options.development_multi_module:
        workloads = (("multi_module", multi_module),)
    development = options.development_file_search or options.development_multi_module
    if options.partition_growth:
        workloads = (("multi_module", partial(multi_module, extra_steps=24)),)
    if options.brownie_snapshot:
        snapshot = options.brownie_snapshot.resolve(strict=True)
        workloads = (("brownie", lambda root, stage: brownie(snapshot, root, stage)),)
    with tempfile.TemporaryDirectory(prefix="fairyc-rebuild-") as directory:
        for name, workload in workloads:
            samples = {label: [] for label, _ in compilers}
            for sample in range(options.samples):
                for label, binary in compilers if sample % 2 == 0 else reversed(compilers):
                    root = Path(directory) / f"{name}-{label}-{sample}"
                    samples[label].extend(measure(
                        root, binary, label, workload, sample, name != "multi_module",
                        baseline_timings=options.partition_growth or development,
                        development=development,
                    ))
            if "baseline" in samples and [row["stdout_sha256"] for row in samples["baseline"]] != [
                row["stdout_sha256"] for row in samples["candidate"]
            ]:
                raise RuntimeError(f"{name}: baseline and candidate program stdout differ")
            result[name] = {
                "median_seconds": {
                    label: {stage: median(row["seconds"] for row in rows if row["stage"] == stage)
                            for stage in STAGES}
                    for label, rows in samples.items()
                },
                "samples": samples,
            }
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
