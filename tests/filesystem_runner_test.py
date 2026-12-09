# SPDX-License-Identifier: Apache-2.0
"""Offline regressions for filesystem execution evidence, not simulated native passes."""

import copy
import importlib.util
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts/test-filesystem.py"
SPEC = importlib.util.spec_from_file_location("filesystem_runner", SCRIPT)
runner = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(runner)


def run_script(system: str, env: dict[str, str]) -> subprocess.CompletedProcess[str]:
    """Select the fixture platform inside the child, independent of the real host."""
    bootstrap = (
        "import runpy, sys\n"
        "from unittest.mock import patch\n"
        "with patch('platform.system', return_value=sys.argv[2]):\n"
        "    runpy.run_path(sys.argv[1], run_name='__main__')\n"
    )
    return subprocess.run(
        [sys.executable, "-c", bootstrap, str(SCRIPT), system],
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )


def successful_events() -> list[dict]:
    """Model the Go JSON wire format including leaf-owned child transcripts."""

    def event(action: str, name: str = "", output: str = "") -> dict:
        result = {"Package": runner.PACKAGE, "Action": action}
        if name:
            result["Test"] = name
        if output:
            result["Output"] = output
        return result

    events = [event("start"), event("run", runner.TEST)]
    for scenario in runner.SCENARIOS:
        name = runner.TEST + "/" + scenario
        events.extend(
            [
                event("run", name),
                event("output", name, "    removal_filesystem_linux_test.go:53: \n"),
                event("output", name, "        === RUN   " + runner.TEST + "\n"),
                event(
                    "output", name, "        --- PASS: " + runner.TEST + " (0.01s)\n"
                ),
                event("output", name, "        PASS\n"),
                event("pass", name),
            ]
        )
    return events + [event("pass", runner.TEST), event("pass")]


class EvidenceTests(unittest.TestCase):
    def verify(self, events: list[dict]) -> dict:
        with tempfile.TemporaryDirectory() as directory:
            log = Path(directory) / "test.jsonl"
            log.write_text("".join(json.dumps(event) + "\n" for event in events))
            return runner.verify_log(log)

    def test_complete_parent_and_twelve_children(self) -> None:
        result = self.verify(successful_events())
        self.assertTrue(result["passed"], result["errors"])
        self.assertEqual(set(result["scenarios"]), set(runner.SCENARIOS))
        self.assertTrue(
            all(item["child_verified"] for item in result["scenarios"].values())
        )

    def test_rejects_false_green_streams(self) -> None:
        good = successful_events()
        leaf = runner.TEST + "/" + runner.SCENARIOS[0]
        mutations = {
            "zero tests": [good[0], good[-1]],
            "missing leaf": [event for event in good if event.get("Test") != leaf],
            "duplicate leaf": good
            + [event for event in good if event.get("Test") == leaf],
            "missing parent": [
                event for event in good if event.get("Test") != runner.TEST
            ],
            "child zero work": [
                event
                for event in good
                if not (
                    event.get("Test") == leaf and "=== RUN" in event.get("Output", "")
                )
            ],
            "child missing pass": [
                event
                for event in good
                if not (
                    event.get("Test") == leaf and "--- PASS" in event.get("Output", "")
                )
            ],
            "duplicate child": good
            + [
                event
                for event in good
                if event.get("Test") == leaf and event["Action"] == "output"
            ],
            "no child output": [event for event in good if event["Action"] != "output"],
            "package incomplete": good[:-1],
            "cached": good
            + [
                {
                    "Package": runner.PACKAGE,
                    "Action": "output",
                    "Output": "ok (cached)\n",
                }
            ],
            "child skipped": good
            + [
                {
                    "Package": runner.PACKAGE,
                    "Action": "output",
                    "Test": leaf,
                    "Output": "--- SKIP: child\n",
                }
            ],
            "child failed": good
            + [
                {
                    "Package": runner.PACKAGE,
                    "Action": "output",
                    "Test": leaf,
                    "Output": "FAIL\n",
                }
            ],
        }
        for action in ("skip", "fail"):
            events = copy.deepcopy(good)
            next(
                event
                for event in events
                if event.get("Test") == leaf and event["Action"] == "pass"
            )["Action"] = action
            mutations[action] = events
        for name, events in mutations.items():
            with self.subTest(name=name):
                result = self.verify(events)
                self.assertFalse(result["passed"])
                self.assertTrue(result["errors"])

    def test_invalid_or_unreadable_logs(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "log"
            self.assertFalse(runner.verify_log(path)["passed"])
            for text in ("not json", "null", "[]", "{}", '{"Package": "wrong"}'):
                with self.subTest(text=text):
                    path.write_text(text)
                    self.assertFalse(runner.verify_log(path)["passed"])


class InvocationTests(unittest.TestCase):
    def invoke(self, statuses: tuple[int, int], incomplete_first: bool = False) -> dict:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            fake_go = root / "go"
            fake_go.write_text(
                f"#!{sys.executable}\n"
                "import json, os, pathlib, sys\n"
                "root = pathlib.Path(os.environ['RUNNER_FIXTURE'])\n"
                "if sys.argv[1] != 'test':\n"
                "    print('offline fixture probe')\n"
                "    sys.exit(0)\n"
                "mode = os.environ['CGO_ENABLED']\n"
                "with (root / 'calls').open('a') as calls:\n"
                "    calls.write(json.dumps({'mode': mode, 'args': sys.argv[1:],\n"
                "        'toolchain': os.environ['GOTOOLCHAIN'],\n"
                "        'goflags': os.environ['GOFLAGS'],\n"
                "        'helper': os.environ.get('COMPLYCTL_TEST_REMOVAL_MOUNT_HELPER')}) + '\\n')\n"
                "sys.stdout.write((root / (mode + '.jsonl')).read_text())\n"
                "print('retained stderr ' + mode, file=sys.stderr)\n"
                "sys.exit(int((root / (mode + '.status')).read_text()))\n"
            )
            fake_go.chmod(0o755)
            for mode, status in zip(("1", "0"), statuses, strict=True):
                events = successful_events()
                if mode == "1" and incomplete_first:
                    events = events[:1] + events[-1:]
                (root / (mode + ".jsonl")).write_text(
                    "".join(json.dumps(event) + "\n" for event in events)
                )
                (root / (mode + ".status")).write_text(str(status))
            env = dict(
                os.environ,
                PATH=str(root) + os.pathsep + os.environ["PATH"],
                RUNNER_FIXTURE=directory,
                FILESYSTEM_ARTIFACTS=directory,
                FILESYSTEM_BUILD_TMPDIR=directory,
                FILESYSTEM_TMPDIR=directory,
                GOFLAGS="-run=Nothing",
                COMPLYCTL_TEST_REMOVAL_MOUNT_HELPER="1",
            )
            result = run_script("Linux", env)
            manifests = list(root.glob("filesystem-*/manifest.json"))
            self.assertEqual(len(manifests), 1, result.stderr)
            manifest = json.loads(manifests[0].read_text())
            self.assertEqual(manifest["host"], "Linux")
            self.assertEqual(
                [mode["exit_status"] for mode in manifest["modes"]], list(statuses)
            )
            calls = [
                json.loads(line) for line in (root / "calls").read_text().splitlines()
            ]
            self.assertEqual([call["mode"] for call in calls], ["1", "0"])
            for call, mode in zip(calls, manifest["modes"], strict=True):
                for flag in (
                    "-count=1",
                    "-mod=vendor",
                    "-tags=filesystem",
                    "-run=^" + runner.TEST + "$",
                    "./internal/evidencecleanup",
                ):
                    self.assertIn(flag, call["args"])
                self.assertEqual("-race" in call["args"], call["mode"] == "1")
                self.assertEqual(call["toolchain"], "local")
                self.assertEqual(call["goflags"], "")
                self.assertIsNone(call["helper"])
                self.assertIn(
                    "retained stderr " + call["mode"], Path(mode["stderr"]).read_text()
                )
                self.assertTrue(Path(mode["log"]).is_file())
            self.assertEqual(result.returncode == 0, manifest["passed"])
            return manifest

    def test_success_requires_both_modes(self) -> None:
        self.assertTrue(self.invoke((0, 0))["passed"])

    def test_linux_fixtures_are_independent_of_parent_platform(self) -> None:
        for host in ("Darwin", "Linux"):
            with (
                self.subTest(host=host),
                patch.object(runner.platform, "system", return_value=host),
            ):
                self.assertTrue(self.invoke((0, 0))["passed"])

    def test_both_statuses_retained_after_first_mode_failure(self) -> None:
        for statuses in ((9, 0), (0, 7), (9, 7)):
            with self.subTest(statuses=statuses):
                self.assertFalse(self.invoke(statuses)["passed"])

    def test_incomplete_first_mode_still_attempts_second(self) -> None:
        manifest = self.invoke((0, 0), incomplete_first=True)
        self.assertFalse(manifest["passed"])
        self.assertFalse(manifest["modes"][0]["verification"]["passed"])
        self.assertTrue(manifest["modes"][1]["passed"])

    def test_non_linux_fails_with_retained_manifest(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            result = run_script(
                "Darwin", dict(os.environ, FILESYSTEM_ARTIFACTS=directory)
            )
            self.assertEqual(result.returncode, 1)
            self.assertIn("requires Linux", result.stderr)
            manifest = json.loads(
                next(Path(directory).glob("*/manifest.json")).read_text()
            )
            self.assertEqual(manifest["host"], "Darwin")
            self.assertFalse(manifest["passed"])
            self.assertIn("requires Linux", manifest["error"])
            self.assertEqual(manifest["modes"], [])


if __name__ == "__main__":
    unittest.main()
