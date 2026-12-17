"""Linux PGO regression using the real compiler and process argument SDK."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


class TrainingTest(unittest.TestCase):
    def test_baseline_uses_original_argv_zero(self):
        compiler = shutil.which(os.environ.get("FAIRYC", "fairyc"))
        self.assertIsNotNone(compiler)
        example = Path(__file__).resolve().parents[3] / "examples/native_backend"
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            shutil.copy(example / "fairy.toml", root)
            (root / "src").mkdir()
            (root / "src/main.fy").write_text("""use std.process as process
use std.bytes as bytes

@effects(filesystem)
main() -> i32 {
    var path: [128]u8 = [0 repeat 128]
    n: usize = switch (process.arg(0, edit path)) {
        case .ok(n) : { n }
        case .err(_) : { return 2 }
    }
    name: view []u8 = view path
    if bytes.equal(name[..n], b"build/native-backend") { return 42 }
    return 17
}
""")
            plan = {"program": "native-backend", "runs": [[]], "exitCodes": [42]}
            (root / "plan.json").write_text(json.dumps(plan))
            subprocess.run([compiler, "profile", "train", "--plan", "plan.json"],
                           cwd=root, check=True, timeout=180)
            subprocess.run([compiler, "profile", "verify"], cwd=root, check=True, timeout=60)
            report = json.loads((root / "build/fairyc-profile/report.json").read_text())
            self.assertEqual(len(report["evaluationBaselineNs"]), 7)
            self.assertEqual(len(report["evaluationTrainedNs"]), 7)

    def test_standalone_verify_checks_current_and_saved_plan(self):
        compiler = shutil.which(os.environ.get("FAIRYC", "fairyc"))
        self.assertIsNotNone(compiler)
        example = Path(__file__).resolve().parents[3] / "examples/native_backend"
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            shutil.copy(example / "fairy.toml", root)
            shutil.copytree(example / "src", root / "src")
            plan = {"program": "native-backend", "runs": [[]], "exitCodes": [42]}
            (root / "plan.json").write_text(json.dumps(plan, indent=2))
            cmd = [sys.executable, str(Path(__file__).resolve().with_name("train.py")),
                   "--compiler", compiler, "--plan", "plan.json", "--output", "trial"]
            subprocess.run(cmd, cwd=root, check=True, timeout=180)
            verify = [*cmd, "--verify"]
            subprocess.run(verify, cwd=root, check=True, timeout=60)
            for name in ("plan.json", "trial/plan.json"):
                with self.subTest(name=name):
                    path = root / name
                    saved = path.read_bytes()
                    path.write_text(json.dumps(dict(plan, runs=[["changed"]]), sort_keys=True))
                    result = subprocess.run(verify, cwd=root, capture_output=True, timeout=60)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn(b"training inputs changed: planSHA256", result.stderr)
                    path.write_bytes(saved)
            with (root / "src/main.fy").open("a") as source:
                source.write("// changed input\n")
            result = subprocess.run(verify, cwd=root, capture_output=True, timeout=60)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn(b"training inputs changed: sources", result.stderr)


if __name__ == "__main__":
    unittest.main()
