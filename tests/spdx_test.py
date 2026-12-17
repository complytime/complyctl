# SPDX-License-Identifier: Apache-2.0
"""Offline SPDX hook regressions; all file operations use disposable checkouts."""

from __future__ import annotations

import contextlib
import importlib.util
import io
import os
import shutil
import stat
import subprocess
import sys
from collections.abc import Iterator
from pathlib import Path
from typing import Any, BinaryIO
from unittest import mock

import pytest

SCRIPT = Path(__file__).resolve().parents[1] / "scripts/check-and-fix-spdx.py"
HEADER = b"# SPDX-License-Identifier: Apache-2.0\n"
TIMEOUT_SECONDS = 10
NON_PHYSICAL_SEPARATORS = (
    pytest.param(b"\x0b", id="vertical-tab"),
    pytest.param(b"\x0c", id="form-feed"),
    pytest.param(b"\x1c", id="file-separator"),
    pytest.param(b"\x1d", id="group-separator"),
    pytest.param(b"\x1e", id="record-separator"),
    pytest.param(b"\xc2\x85", id="next-line"),
    pytest.param(b"\xe2\x80\xa8", id="line-separator"),
    pytest.param(b"\xe2\x80\xa9", id="paragraph-separator"),
)


class TestSPDX:
    """Run the actual hook only against isolated, canonical fixture checkouts."""

    @pytest.fixture(autouse=True)
    def setup_checkout(self, tmp_path: Path) -> None:
        """Copy the hook into an independent checkout for each test invocation."""
        self.sandbox = tmp_path.resolve()
        self.root = self.sandbox / "checkout"
        self.script = self.root / "scripts" / SCRIPT.name
        self.script.parent.mkdir(parents=True)
        shutil.copyfile(SCRIPT, self.script)
        spec = importlib.util.spec_from_file_location("spdx_fixture", self.script)
        assert spec is not None and spec.loader is not None
        self.hook = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(self.hook)

    def write(self, relative: str, content: bytes = b"VALUE = 1\n") -> Path:
        """Create an input only in this test's disposable checkout."""
        path = self.root / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(content)
        return path

    def run_hook(
        self, *paths: str | Path, cwd: Path | None = None
    ) -> subprocess.CompletedProcess[str]:
        """Capture bounded hook execution without touching the developer checkout."""
        return subprocess.run(
            [sys.executable, str(self.script), *map(str, paths)],
            cwd=cwd or self.root,
            env={**os.environ, "PYTHONDONTWRITEBYTECODE": "1"},
            capture_output=True,
            text=True,
            timeout=TIMEOUT_SECONDS,
            check=False,
        )

    def assert_refused(self, result: subprocess.CompletedProcess[str]) -> None:
        """Require a handled per-file refusal, not a crashing process."""
        assert result.returncode == 1, result.stdout + result.stderr
        assert "Error processing file " in result.stderr
        assert "Traceback" not in result.stderr
        assert "Fixed" not in result.stdout + result.stderr

    def test_repairs_supported_sources_and_preserves_modes(self) -> None:
        for suffix, prefix in (("py", b"#"), ("sh", b"#"), ("go", b"//")):
            body = b"package example\n" if suffix == "go" else b"echo example\n"
            path = self.write(f"source.{suffix}", body)
            path.chmod(0o750)
            result = self.run_hook(path.name)
            assert result.returncode == 1, result.stderr
            assert f"Fixed SPDX line in {path.name}" in result.stdout
            expected = prefix + b" SPDX-License-Identifier: Apache-2.0\n" + body
            assert path.read_bytes() == expected
            assert stat.S_IMODE(path.stat().st_mode) == 0o750
            result = self.run_hook(path.name)
            assert result.returncode == 0, result.stderr
            assert path.read_bytes() == expected

    def test_preserves_shebang_and_crlf_body(self) -> None:
        body = b"#!/usr/bin/env python3\r\nprint('hello')\r\n"
        path = self.write("script.py", body)
        result = self.run_hook(path)
        assert result.returncode == 1, result.stderr
        assert path.read_bytes() == b"#!/usr/bin/env python3\r\n" + HEADER + b"print('hello')\r\n"

    def test_shebang_without_newline_stays_separate(self) -> None:
        path = self.write("script.sh", b"#!/bin/sh")
        result = self.run_hook(path)
        assert result.returncode == 1, result.stderr
        assert path.read_bytes() == b"#!/bin/sh\n" + HEADER

    @pytest.mark.parametrize("separator", NON_PHYSICAL_SEPARATORS)
    @pytest.mark.parametrize(
        "newline",
        (b"\n", b"\r\n", b"\r", b""),
        ids=("lf", "crlf", "cr", "no-final-newline"),
    )
    def test_preserves_control_characters_in_shebang(
        self, separator: bytes, newline: bytes
    ) -> None:
        shebang = b'#!/usr/bin/env -S python3 -X "foo' + separator + b'bar"'
        body = b'print("ok")' + newline if newline else b""
        path = self.write("script.py", shebang + newline + body)
        path.chmod(0o750)
        expected = shebang + (newline or b"\n") + HEADER + body

        result = self.run_hook(path)
        assert result.returncode == 1, result.stderr
        assert result.stderr == ""
        assert f"Fixed SPDX line in {path}" in result.stdout
        assert path.read_bytes() == expected
        assert stat.S_IMODE(path.stat().st_mode) == 0o750

        result = self.run_hook(path)
        assert result.returncode == 0, result.stderr
        assert result.stdout == result.stderr == ""
        assert path.read_bytes() == expected

    @pytest.mark.parametrize("separator", NON_PHYSICAL_SEPARATORS)
    def test_compliant_header_uses_physical_line_count(self, separator: bytes) -> None:
        original = b"#!/usr/bin/env python3\n# " + separator * 3 + b"\n" + HEADER
        path = self.write("compliant.py", original)
        result = self.run_hook(path)
        assert result.returncode == 0, result.stderr
        assert result.stdout == result.stderr == ""
        assert path.read_bytes() == original

    @pytest.mark.parametrize("separator", NON_PHYSICAL_SEPARATORS)
    def test_repaired_shebang_remains_executable(self, separator: bytes) -> None:
        # Use this interpreter directly: env -S is not available on every POSIX host.
        shebang = b"#!" + os.fsencode(sys.executable) + b' -X "foo' + separator + b'bar"\n'
        body = b'print("ok")\n'
        path = self.write("executable.py", shebang + body)
        path.chmod(0o750)

        before = subprocess.run(
            [str(path)], capture_output=True, text=True, timeout=TIMEOUT_SECONDS, check=False
        )
        assert before.returncode == 0, before.stderr
        assert before.stdout == "ok\n"
        assert before.stderr == ""

        repaired = self.run_hook(path)
        assert repaired.returncode == 1, repaired.stderr
        assert repaired.stderr == ""
        assert path.read_bytes() == shebang + HEADER + body
        assert stat.S_IMODE(path.stat().st_mode) == 0o750

        after = subprocess.run(
            [str(path)], capture_output=True, text=True, timeout=TIMEOUT_SECONDS, check=False
        )
        assert after.returncode == 0, after.stderr
        assert after.stdout == before.stdout
        assert after.stderr == ""

    def test_empty_source_is_repaired(self) -> None:
        path = self.write("empty.py", b"")
        assert self.run_hook(path).returncode == 1
        assert path.read_bytes() == HEADER

    def test_compliant_read_only_source_needs_no_write_access(self) -> None:
        path = self.write("source.py", HEADER + b"VALUE = 1\r\n")
        original = path.read_bytes()
        path.chmod(0o444)
        assert self.run_hook(path).returncode == 0
        assert path.read_bytes() == original
        assert stat.S_IMODE(path.stat().st_mode) == 0o444

    def test_absolute_in_root_and_subdirectory_relative_paths(self) -> None:
        path = self.write("nested/source.py")
        result = self.run_hook("source.py", cwd=path.parent)
        assert result.returncode == 1, result.stderr
        assert path.read_bytes() == HEADER + b"VALUE = 1\n"
        assert self.run_hook(path, cwd=self.sandbox).returncode == 0

    def test_rejects_outside_paths_even_when_already_compliant(self) -> None:
        outside = self.sandbox / "outside.py"
        outside.write_bytes(HEADER + b"SECRET = 'outside'\n")
        original = outside.read_bytes()
        for argument in ("../outside.py", str(outside)):
            self.assert_refused(self.run_hook(argument))
            assert outside.read_bytes() == original

    def test_cwd_does_not_redefine_checkout_root(self) -> None:
        outside = self.sandbox / "outside.py"
        outside.write_bytes(HEADER)
        self.assert_refused(self.run_hook("outside.py", cwd=self.sandbox))
        assert outside.read_bytes() == HEADER

    def test_prefix_lookalike_is_not_inside_checkout(self) -> None:
        outside = self.sandbox / "checkout-other" / "source.py"
        outside.parent.mkdir()
        outside.write_bytes(HEADER)
        self.assert_refused(self.run_hook(outside))
        assert outside.read_bytes() == HEADER

    def test_rejects_metadata_and_parent_components(self) -> None:
        for relative in (".git/config.py", "nested/.git/config.py", ".GIT/config.py"):
            path = self.write(relative, HEADER)
            self.assert_refused(self.run_hook(relative))
            assert path.read_bytes() == HEADER
        self.write("source.py", HEADER)
        self.write("nested/keep.py", HEADER)
        self.assert_refused(self.run_hook("nested/../source.py"))

    def test_rejects_leaf_and_ancestor_symlinks(self) -> None:
        outside_dir = self.sandbox / "outside"
        outside_dir.mkdir()
        target = outside_dir / "source.py"
        target.write_bytes(HEADER)
        (self.root / "leaf.py").symlink_to(target)
        (self.root / "alias").symlink_to(outside_dir, target_is_directory=True)
        inside = self.write("inside.py", HEADER)
        (self.root / "inside-alias.py").symlink_to(inside)
        for relative in ("leaf.py", "alias/source.py", "inside-alias.py"):
            self.assert_refused(self.run_hook(relative))
            assert target.read_bytes() == HEADER
            assert inside.read_bytes() == HEADER

    def test_rejects_hard_link_without_accessing_content(self) -> None:
        outside = self.sandbox / "outside.py"
        outside.write_bytes(HEADER)
        os.link(outside, self.root / "alias.py")
        self.assert_refused(self.run_hook("alias.py"))
        assert outside.read_bytes() == HEADER

    def test_rejects_directory_and_fifo_without_blocking(self) -> None:
        (self.root / "directory.py").mkdir()
        os.mkfifo(self.root / "pipe.py")
        for relative in ("directory.py", "pipe.py"):
            self.assert_refused(self.run_hook(relative))

    def test_missing_file_is_not_created(self) -> None:
        self.assert_refused(self.run_hook("missing.py"))
        assert not (self.root / "missing.py").exists()

    def test_unsupported_extension_is_not_read(self) -> None:
        path = self.write("unsupported.txt", b"\xff")
        result = self.run_hook(path)
        assert result.returncode == 0, result.stderr
        assert "Skipping" in result.stdout
        assert path.read_bytes() == b"\xff"

    def test_decode_failure_never_writes(self) -> None:
        path = self.write("invalid.py", b"\xff\xfe")
        self.assert_refused(self.run_hook(path))
        assert path.read_bytes() == b"\xff\xfe"

    def test_mixed_batch_processes_independent_inputs(self) -> None:
        path = self.write("valid.py")
        result = self.run_hook("missing.py", path)
        assert result.returncode == 1
        assert "Error processing file missing.py:" in result.stderr
        assert "Traceback" not in result.stderr
        assert f"Fixed SPDX line in {path}" in result.stdout
        assert path.read_bytes() == HEADER + b"VALUE = 1\n"
        assert not (self.root / "missing.py").exists()
        assert self.run_hook(path).returncode == 0

    def test_no_inputs_succeeds(self) -> None:
        result = self.run_hook()
        assert result.returncode == 0, result.stderr
        assert result.stdout == ""

    def test_direct_call_does_not_apply_hook_vendor_exclusion(self) -> None:
        for relative in (
            "vendor/upstream/example.py",
            "internal/vendor_helpers.py",
            "tests/vendor_cases/example.py",
        ):
            path = self.write(relative)
            assert self.run_hook(relative).returncode == 1
            assert path.read_bytes() == HEADER + b"VALUE = 1\n"

    def test_read_error_does_not_request_write_access(self) -> None:
        path = self.write("source.py")
        real_open = os.open
        writes: list[str] = []

        def refuse_read(name: str | Path, flags: int, *args: Any, **kwargs: Any) -> int:
            if str(name) == path.name:
                if flags & (os.O_WRONLY | os.O_RDWR | os.O_TRUNC):
                    writes.append(str(name))
                raise PermissionError("read refused by fixture")
            return real_open(name, flags, *args, **kwargs)

        with (
            mock.patch.object(self.hook.os, "open", side_effect=refuse_read),
            contextlib.redirect_stderr(io.StringIO()) as diagnostics,
            contextlib.redirect_stdout(io.StringIO()) as output,
        ):
            assert self.hook.check_spdx([str(path)]) == 1
        assert f"Error processing file {path}:" in diagnostics.getvalue()
        assert "read refused" in diagnostics.getvalue()
        assert "Traceback" not in diagnostics.getvalue()
        assert writes == []
        assert "Fixed" not in output.getvalue()
        assert path.read_bytes() == b"VALUE = 1\n"

    def test_write_open_failure_is_not_reported_as_repaired(self) -> None:
        path = self.write("source.py")
        real_open = os.open

        def refuse_write(name: str | Path, flags: int, *args: Any, **kwargs: Any) -> int:
            if str(name) == path.name and flags & (os.O_WRONLY | os.O_RDWR):
                raise PermissionError("write refused by fixture")
            return real_open(name, flags, *args, **kwargs)

        with (
            mock.patch.object(self.hook.os, "open", side_effect=refuse_write),
            contextlib.redirect_stderr(io.StringIO()) as diagnostics,
            contextlib.redirect_stdout(io.StringIO()) as output,
        ):
            assert self.hook.check_spdx([str(path)]) == 1
        assert f"Error processing file {path}:" in diagnostics.getvalue()
        assert "write refused" in diagnostics.getvalue()
        assert "Traceback" not in diagnostics.getvalue()
        assert "Fixed" not in output.getvalue()
        assert path.read_bytes() == b"VALUE = 1\n"

    def assert_substitution_refused(self, *, ancestor: bool, writable: bool = False) -> None:
        """Substitute one path component immediately before the corresponding open."""
        original_bytes = b"VALUE = 1\n" if writable else HEADER
        path = self.write("nested/source.py", original_bytes)
        outside = self.sandbox / "outside"
        outside.mkdir()
        (outside / "source.py").write_bytes(HEADER)
        real_open = os.open
        substituted = False

        def substitute(name: str | Path, flags: int, *args: Any, **kwargs: Any) -> int:
            nonlocal substituted
            component = "nested" if ancestor else path.name
            correct_access = not writable or flags & os.O_RDWR
            if not substituted and str(name) == component and correct_access:
                substituted = True
                original = path.parent if ancestor else path
                original.rename(original.with_name(original.name + ".saved"))
                target = outside if ancestor else outside / path.name
                original.symlink_to(target, target_is_directory=ancestor)
            return real_open(name, flags, *args, **kwargs)

        with (
            mock.patch.object(self.hook.os, "open", side_effect=substitute),
            contextlib.redirect_stderr(io.StringIO()) as diagnostics,
            contextlib.redirect_stdout(io.StringIO()) as output,
        ):
            assert self.hook.check_spdx([str(path)]) == 1
        assert substituted
        assert f"Error processing file {path}:" in diagnostics.getvalue()
        assert "Traceback" not in diagnostics.getvalue()
        assert "Fixed" not in output.getvalue()
        assert (outside / path.name).read_bytes() == HEADER

    def test_leaf_symlink_substitution_before_read_is_refused(self) -> None:
        self.assert_substitution_refused(ancestor=False)

    def test_ancestor_symlink_substitution_before_read_is_refused(self) -> None:
        self.assert_substitution_refused(ancestor=True)

    def test_leaf_symlink_substitution_before_write_is_refused(self) -> None:
        self.assert_substitution_refused(ancestor=False, writable=True)

    def test_changed_file_before_repair_is_not_overwritten(self) -> None:
        path = self.write("source.py")
        real_open = os.open
        replacement = b"CONCURRENT = 'preserve'\n"

        def replace_before_write(name: str | Path, flags: int, *args: Any, **kwargs: Any) -> int:
            if str(name) == path.name and flags & os.O_RDWR:
                path.write_bytes(replacement)
            return real_open(name, flags, *args, **kwargs)

        with (
            mock.patch.object(self.hook.os, "open", side_effect=replace_before_write),
            contextlib.redirect_stderr(io.StringIO()) as diagnostics,
            contextlib.redirect_stdout(io.StringIO()) as output,
        ):
            assert self.hook.check_spdx([str(path)]) == 1
        assert (
            f"Error processing file {path}: source changed before repair" in diagnostics.getvalue()
        )
        assert "Traceback" not in diagnostics.getvalue()
        assert "Fixed" not in output.getvalue()
        assert path.read_bytes() == replacement

    def test_replaced_inode_before_repair_is_not_overwritten(self) -> None:
        path = self.write("source.py")
        real_open = os.open
        original = path.read_bytes()

        def replace_inode(name: str | Path, flags: int, *args: Any, **kwargs: Any) -> int:
            if str(name) == path.name and flags & os.O_RDWR:
                path.rename(path.with_suffix(".saved"))
                path.write_bytes(original)
            return real_open(name, flags, *args, **kwargs)

        with (
            mock.patch.object(self.hook.os, "open", side_effect=replace_inode),
            contextlib.redirect_stderr(io.StringIO()) as diagnostics,
            contextlib.redirect_stdout(io.StringIO()) as output,
        ):
            assert self.hook.check_spdx([str(path)]) == 1
        assert (
            f"Error processing file {path}: source changed before repair" in diagnostics.getvalue()
        )
        assert "Traceback" not in diagnostics.getvalue()
        assert "Fixed" not in output.getvalue()
        assert path.read_bytes() == original
        assert path.with_suffix(".saved").read_bytes() == original

    def assert_stream_failure(self, operation: str) -> None:
        """Require the selected write/flush/truncate/close failure to be handled."""
        path = self.write("source.py")
        real_fdopen = os.fdopen

        @contextlib.contextmanager
        def faulty_stream(descriptor: int, mode: str, **kwargs: Any) -> Iterator[BinaryIO]:
            with real_fdopen(descriptor, mode, **kwargs) as stream:
                if mode == "rb":
                    yield stream
                    return
                proxy = mock.Mock(wraps=stream)
                if operation == "short":
                    proxy.write.return_value = 0
                elif operation != "close":
                    getattr(proxy, operation).side_effect = OSError(f"{operation} failed")
                yield proxy
            if operation == "close":
                raise OSError("close failed")

        with (
            mock.patch.object(self.hook.os, "fdopen", side_effect=faulty_stream),
            contextlib.redirect_stderr(io.StringIO()) as diagnostics,
            contextlib.redirect_stdout(io.StringIO()) as output,
        ):
            assert self.hook.check_spdx([str(path)]) == 1
        cause = "incomplete SPDX header write" if operation == "short" else f"{operation} failed"
        assert f"Error processing file {path}: {cause}" in diagnostics.getvalue()
        assert "Traceback" not in diagnostics.getvalue()
        assert "Fixed" not in output.getvalue()

    def test_stream_write_failure_is_reported(self) -> None:
        self.assert_stream_failure("write")

    def test_stream_flush_failure_is_reported(self) -> None:
        self.assert_stream_failure("flush")

    def test_stream_truncate_failure_is_reported(self) -> None:
        self.assert_stream_failure("truncate")

    def test_stream_close_failure_is_reported(self) -> None:
        self.assert_stream_failure("close")

    def test_short_write_is_reported(self) -> None:
        self.assert_stream_failure("short")

    def test_missing_safe_open_support_fails_closed(self) -> None:
        path = self.write("source.py", HEADER)
        with (
            mock.patch.object(self.hook, "HAS_DIRECTORY_RELATIVE_OPEN", False),
            mock.patch.object(self.hook.os, "open") as open_file,
            contextlib.redirect_stderr(io.StringIO()) as diagnostics,
        ):
            assert self.hook.check_spdx([str(path)]) == 1
        open_file.assert_not_called()
        assert f"Error processing file {path}:" in diagnostics.getvalue()
        assert "requires POSIX" in diagnostics.getvalue()
        assert "Traceback" not in diagnostics.getvalue()
        assert path.read_bytes() == HEADER
