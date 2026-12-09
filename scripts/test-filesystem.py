# SPDX-License-Identifier: Apache-2.0
"""Run the opt-in Linux mount tests and retain auditable execution evidence."""

import itertools
import json
import os
import platform
import re
import shlex
import subprocess
import sys
import tempfile
from collections import Counter, defaultdict
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PACKAGE = "github.com/complytime/complyctl/internal/evidencecleanup"
TEST = "TestRemovalLinux_NestedMounts"
SCENARIOS = tuple(
    "/".join(parts)
    for parts in itertools.product(
        ("bind", "tmpfs"), ("prepare", "held"), ("root", "unit", "nested")
    )
)
MODES = (("race-cgo1", "1", ("-race",)), ("cgo0", "0", ()))


def verify_log(path: Path) -> dict:
    """Require unique run/pass events and a real child transcript for every leaf."""
    expected = {TEST} | {TEST + "/" + scenario for scenario in SCENARIOS}
    events: dict[str, Counter] = defaultdict(Counter)
    output: dict[str, str] = defaultdict(str)
    errors = []
    try:
        for line in path.read_text().splitlines():
            event = json.loads(line)
            if event.get("Package") != PACKAGE:
                raise ValueError("unexpected package")
            name = event.get("Test", "")
            action = event["Action"]
            events[name][action] += 1
            text = event.get("Output", "")
            output[name] += text
            if action in ("skip", "fail"):
                errors.append(f"{name or PACKAGE}: {action}")
            if "(cached)" in text or "no tests to run" in text:
                errors.append("cached or zero-work execution")
    except (OSError, ValueError, KeyError, TypeError, AttributeError) as error:
        errors.append(f"invalid test log: {error}")
    if set(events) != expected | {""}:
        errors.append("unexpected or missing test membership")
    for name in sorted(expected):
        if events[name]["run"] != 1 or events[name]["pass"] != 1:
            errors.append(f"{name}: require exactly one run and pass")
    if events[""]["start"] != 1 or events[""]["pass"] != 1:
        errors.append("require exactly one package start and pass")
    scenarios = {}
    for scenario in SCENARIOS:
        name = TEST + "/" + scenario
        lines = [line.strip() for line in output[name].splitlines()]
        # Child output is logged by its owning leaf, not inferred from the
        # parent's status. An empty child can exit zero and print PASS.
        child_passes = sum(
            re.fullmatch(r"--- PASS: " + TEST + r" \([0-9.]+s\)", line) is not None
            for line in lines
        )
        child_ok = (
            lines.count("=== RUN   " + TEST) == 1
            and child_passes == 1
            and lines.count("PASS") == 1
            and not any("SKIP" in line or "FAIL" in line for line in lines)
        )
        passed = events[name]["run"] == events[name]["pass"] == 1 and child_ok
        scenarios[scenario] = {"passed": passed, "child_verified": child_ok}
        if not child_ok:
            errors.append(
                f"{scenario}: missing, duplicate, failed or skipped child test"
            )
    return {"passed": not errors, "errors": errors, "scenarios": scenarios}


def probe(command: list[str], env: dict[str, str]) -> dict:
    """Record failed or unavailable probes rather than guessing host facilities."""
    try:
        result = subprocess.run(
            command, cwd=ROOT, env=env, capture_output=True, text=True, check=False
        )
        return {
            "command": command,
            "status": result.returncode,
            "output": result.stdout,
            "stderr": result.stderr,
        }
    except OSError as error:
        return {"command": command, "status": None, "unavailable": str(error)}


def context(env: dict[str, str]) -> dict:
    """Capture only source identity and runtime values relevant to this suite."""
    commands = {
        "revision": ["git", "rev-parse", "HEAD"],
        "dirty_state": ["git", "status", "--porcelain"],
        "go_version": ["go", "version"],
        "go_env": [
            "go",
            "env",
            "-json",
            "GOVERSION",
            "GOTOOLCHAIN",
            "GOOS",
            "GOARCH",
            "GOHOSTOS",
            "GOHOSTARCH",
            "CGO_ENABLED",
            "CC",
            "GOFLAGS",
            "GOEXPERIMENT",
            "GOMOD",
            "GOWORK",
        ],
        "kernel": ["uname", "-a"],
        "selinux": ["getenforce"],
        "identity": ["id"],
        "namespace_probe": [
            "unshare",
            "--user",
            "--map-root-user",
            "--mount",
            "--propagation",
            "private",
            "true",
        ],
    }
    result = {name: probe(command, env) for name, command in commands.items()}
    for filename in (
        "/etc/os-release",
        "/proc/sys/user/max_user_namespaces",
        "/proc/sys/user/max_mnt_namespaces",
        "/proc/sys/kernel/unprivileged_userns_clone",
        "/proc/sys/kernel/apparmor_restrict_unprivileged_userns",
        "/proc/self/status",
        "/sys/fs/selinux/enforce",
    ):
        try:
            text = Path(filename).read_text()
            if filename == "/proc/self/status":
                text = "\n".join(
                    line
                    for line in text.splitlines()
                    if line.startswith(("Cap", "NoNewPrivs:", "Seccomp"))
                )
            result[filename] = {"output": text}
        except OSError as error:
            result[filename] = {"unavailable": str(error)}
    for namespace in ("user", "mnt"):
        filename = f"/proc/self/ns/{namespace}"
        try:
            result[filename] = {"output": os.readlink(filename)}
        except OSError as error:
            result[filename] = {"unavailable": str(error)}
    return result


def run_mode(
    name: str,
    cgo: str,
    flags: tuple[str, ...],
    env: dict[str, str],
    fixture: str,
    artifacts: Path,
) -> dict:
    """Keep command status separate from evidence validation, including on failure."""
    mode_env = dict(env, CGO_ENABLED=cgo)
    command = [
        "go",
        "test",
        "-json",
        "-mod=vendor",
        "-count=1",
        "-tags=filesystem",
        "-run=^" + TEST + "$",
        *flags,
        "-exec",
        shlex.join(["env", "TMPDIR=" + fixture, "GOTMPDIR=" + fixture]),
        "./internal/evidencecleanup",
    ]
    log = artifacts / (name + ".jsonl")
    stderr = artifacts / (name + ".stderr")
    status = None
    with log.open("w") as stdout_file, stderr.open("w") as stderr_file:
        try:
            status = subprocess.run(
                command,
                cwd=ROOT,
                env=mode_env,
                stdout=stdout_file,
                stderr=stderr_file,
                check=False,
            ).returncode
        except OSError as error:
            stderr_file.write(str(error) + "\n")
    verification = verify_log(log)
    return {
        "mode": name,
        "command": command,
        "CGO_ENABLED": cgo,
        "exit_status": status,
        "go_env": probe(
            ["go", "env", "-json", "CGO_ENABLED", "GOOS", "GOARCH"], mode_env
        ),
        "log": str(log),
        "stderr": str(stderr),
        "verification": verification,
        "passed": status == 0 and verification["passed"],
    }


def main() -> int:
    """Attempt both modes and retain the manifest even when either fails."""
    build_tmp = os.environ.get("FILESYSTEM_BUILD_TMPDIR", tempfile.gettempdir())
    artifact_parent = os.environ.get("FILESYSTEM_ARTIFACTS")
    if artifact_parent:
        Path(artifact_parent).mkdir(parents=True, exist_ok=True)
    artifacts = Path(
        tempfile.mkdtemp(prefix="filesystem-", dir=artifact_parent or build_tmp)
    )
    print(f"Filesystem evidence: {artifacts}", flush=True)
    manifest: dict = {"host": platform.system(), "modes": [], "passed": False}
    manifest_path = artifacts / "manifest.json"
    try:
        if platform.system() != "Linux":
            raise RuntimeError("test-filesystem requires Linux; no tests were run")
        env = dict(
            os.environ,
            GOTOOLCHAIN="local",
            GOWORK="off",
            GOFLAGS="",
            TMPDIR=build_tmp,
            GOTMPDIR=build_tmp,
        )
        # A caller's helper selector must never turn the parent into a child.
        for key in (
            "COMPLYCTL_TEST_REMOVAL_MOUNT_HELPER",
            "REMOVAL_KIND",
            "REMOVAL_WHEN",
            "REMOVAL_TARGET",
        ):
            env.pop(key, None)
        fixture = str(
            Path(os.environ.get("FILESYSTEM_TMPDIR", tempfile.gettempdir())).resolve()
        )
        manifest.update(
            build_tmp=build_tmp,
            fixture_tmp=fixture,
            context=context(env),
            environment={
                key: env[key]
                for key in ("GOTOOLCHAIN", "GOWORK", "GOFLAGS", "TMPDIR", "GOTMPDIR")
            },
        )
        for name, cgo, flags in MODES:
            result = run_mode(name, cgo, flags, env, fixture, artifacts)
            manifest["modes"].append(result)
            manifest_path.write_text(json.dumps(manifest, indent=2) + "\n")
            count = sum(
                item["passed"] for item in result["verification"]["scenarios"].values()
            )
            print(
                f"{name}: status={result['exit_status']}, verified={count}/{len(SCENARIOS)}, "
                f"passed={result['passed']}",
                flush=True,
            )
        manifest["passed"] = all(mode["passed"] for mode in manifest["modes"])
    except (OSError, RuntimeError) as error:
        manifest["error"] = str(error)
        print(str(error), file=sys.stderr)
    finally:
        manifest_path.write_text(json.dumps(manifest, indent=2) + "\n")
    return 0 if manifest["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
