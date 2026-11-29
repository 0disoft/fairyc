import io
import json
import unittest

from linux_phase2_evidence import CASES, ROOTS, collect


def events(action="pass"):
    return [{"Package": p, "Test": t, "Action": action} for p, t in sorted(ROOTS | CASES)]


class LinuxPhase2Evidence(unittest.TestCase):
    def run_events(self, items):
        output = io.StringIO()
        report = collect((json.dumps(item) for item in items), output)
        return report, output.getvalue()

    def test_requires_all_native_cases_and_parent_results(self):
        report, _ = self.run_events(events())
        self.assertTrue(report["complete"])
        self.assertEqual(report["schema"], "fairyc.phase2-linux-evidence/v5")
        self.assertEqual(len(report["passedCases"]), 40)
        for missing in sorted(ROOTS | CASES):
            with self.subTest(missing=missing):
                report, _ = self.run_events([
                    e for e in events() if (e["Package"], e["Test"]) != missing
                ])
                self.assertFalse(report["complete"])
                self.assertEqual(len(report["missing"]), 1)

    def test_profile_only_helper_results_cannot_replace_linux_compiler_matrix(self):
        for test in ("TestBytesEqualExecution", "TestBytesCompareExecution", "TestCheckedI64DecimalExecution", "TestSDKFileBufferExecution"):
            with self.subTest(test=test):
                package = "github.com/0disoft/fairyc/internal/cli"
                items = [e for e in events() if e["Test"] not in {
                    f"{test}/{compiler}/{profile}"
                    for compiler in ("gcc", "clang") for profile in ("low", "optimized")
                }]
                items += [{"Package": package, "Test": f"{test}/{profile}", "Action": "pass"}
                          for profile in ("low", "optimized")]
                report, _ = self.run_events(items)
                self.assertFalse(report["complete"])
                self.assertEqual(len(report["missing"]), 4)

    def test_previous_v4_results_do_not_prove_file_buffer_execution(self):
        added = {"TestFileBufferNative", "TestSDKFileBufferExecution"}
        report, _ = self.run_events([
            e for e in events() if e["Test"].split("/")[0] not in added
        ])
        self.assertFalse(report["complete"])
        self.assertEqual(len(report["passedCases"]), 32)
        self.assertEqual(len(report["missing"]), 10)

    def test_skip_failure_duplicate_and_unrelated_failure_reject_receipt(self):
        package, test = sorted(CASES)[0]
        for action in ("skip", "fail", "pass"):
            with self.subTest(action=action):
                report, _ = self.run_events(events() + [
                    {"Package": package, "Test": test, "Action": action}
                ])
                self.assertFalse(report["complete"])
        for action in ("fail", "build-fail"):
            report, _ = self.run_events(events() + [{"Package": "other", "Action": action}])
            self.assertFalse(report["complete"])

    def test_keeps_selected_output_and_failure_tail_without_success_noise(self):
        package, test = sorted(CASES)[0]
        report, output = self.run_events([
            {"Package": package, "Test": test, "Action": "output", "Output": "native proof\n"},
            {"Package": "other", "Test": "TestOK", "Action": "output", "Output": "noise\n"},
            {"Package": "other", "Test": "TestOK", "Action": "pass"},
            {"Package": "other", "Test": "TestBad", "Action": "output", "Output": "bad assertion\n"},
            {"Package": "other", "Test": "TestBad", "Action": "fail"},
        ] + events())
        self.assertFalse(report["complete"])
        self.assertIn("native proof", output)
        self.assertIn("bad assertion", output)
        self.assertNotIn("noise", output)

    def test_ranks_twenty_test_and_subtest_results_from_the_whole_stream(self):
        items = [
            {"Package": "example/suite", "Test": f"TestCase/{i}", "Action": "pass", "Elapsed": i}
            for i in range(25)
        ]
        items += [
            {"Package": "example/suite", "Test": "TestCase", "Action": "pass", "Elapsed": 30},
            {"Package": "example/peer", "Test": "TestCase/24", "Action": "skip", "Elapsed": 24},
            {"Package": "example/suite", "Action": "pass", "Elapsed": 120},
            {"Package": "example/suite", "Test": "TestIncomplete", "Action": "run", "Elapsed": 120},
        ]
        report, output = self.run_events(items + events())
        self.assertTrue(report["complete"])
        self.assertEqual(len(report["passedCases"]), 40)
        self.assertEqual(output.splitlines()[:-1], [
            "Slowest Go tests (up to 20, including subtests):",
            "  30s pass example/suite::TestCase",
            "  24s skip example/peer::TestCase/24",
            *[f"  {i}s pass example/suite::TestCase/{i}" for i in range(24, 6, -1)],
        ])
        self.assertEqual(json.loads(output.splitlines()[-1]), report)

    def test_reports_failure_timing_and_ignores_invalid_timing_metadata(self):
        items = [
            {"Package": "example/suite", "Test": "TestBad/subtest", "Action": "fail", "Elapsed": 3.5},
            {"Package": "example/suite", "Test": "TestInvalid", "Action": "pass", "Elapsed": "99"},
        ]
        report, output = self.run_events(events() + items)
        self.assertFalse(report["complete"])
        self.assertEqual(report["errors"], ["failed: example/suite::TestBad/subtest"])
        self.assertIn("3.5s fail example/suite::TestBad/subtest", output)
        self.assertNotIn("TestInvalid", output)

    def test_package_failure_names_only_unfinished_running_tests(self):
        package = "example/timeout"
        items = [
            ("TestBusy", "run"),
            ("TestBusy/child", "run"),
            ("TestPaused", "run"),
            ("TestPaused", "pause"),
            ("TestResumed", "run"),
            ("TestResumed", "pause"),
            ("TestResumed", "cont"),
            ("TestFinished", "run"),
            ("TestFinished", "pass"),
            ("", "fail"),
        ]
        report, output = self.run_events(events() + [
            {"Package": package, "Test": test, "Action": action}
            for test, action in items
        ])
        self.assertFalse(report["complete"])
        self.assertEqual(report["errors"], [f"failed: {package}::"])
        self.assertIn(
            f"{package}: test still running at package failure: TestBusy, TestBusy/child, TestResumed",
            output,
        )
        self.assertNotIn("TestPaused", output)
        self.assertNotIn("TestFinished", output)

    def test_empty_malformed_and_wrong_identity_cannot_pass(self):
        for lines in ([], ["not-json"], ["[]"], [json.dumps({"Action": "pass", "Package": "wrong"})]):
            with self.subTest(lines=lines):
                self.assertFalse(collect(lines, io.StringIO())["complete"])


if __name__ == "__main__":
    unittest.main()
