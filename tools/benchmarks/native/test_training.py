"""Linux PGO regression using the real compiler and process argument SDK."""
import json
import os
from pathlib import Path
import shutil
import subprocess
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


if __name__ == "__main__":
    unittest.main()
