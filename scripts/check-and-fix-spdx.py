#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""This script checks for and adds an SPDX line in the comments of source files."""

from __future__ import annotations

import argparse
import io
import os
import stat
import sys
from collections.abc import Iterator, Sequence
from contextlib import ExitStack, contextmanager
from pathlib import Path
from typing import BinaryIO

CHECKOUT_ROOT = Path(__file__).resolve().parents[1]
METADATA_DIRECTORY = ".git"
HAS_DIRECTORY_RELATIVE_OPEN = os.open in os.supports_dir_fd
SPDX_LINE = "SPDX-License-Identifier: Apache-2.0"
COMMENT_STYLES = {
    ".py": "#",
    ".sh": "#",
    ".go": "//",
}


def _relative_parts(file_path: Path) -> tuple[str, ...]:
    """Bind CLI paths to this script's checkout, never to an arbitrary caller root."""
    absolute = file_path if file_path.is_absolute() else Path.cwd() / file_path
    parts = absolute.relative_to(CHECKOUT_ROOT).parts
    if not parts or any(part == ".." or part.casefold() == METADATA_DIRECTORY for part in parts):
        raise ValueError("path must name a source file inside the checkout, outside .git")
    return parts


def _require_safe_open() -> None:
    """Fail closed rather than silently following links on unsupported platforms."""
    required_flags = ("O_DIRECTORY", "O_NOFOLLOW", "O_NONBLOCK")
    if not all(hasattr(os, flag) for flag in required_flags) or not HAS_DIRECTORY_RELATIVE_OPEN:
        raise OSError("safe directory-relative file access requires POSIX open support")


@contextmanager
def _parent_directory(parts: tuple[str, ...]) -> Iterator[int]:
    """Walk through non-symlink directory descriptors without reopening full paths."""
    _require_safe_open()
    flags = os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW
    with ExitStack() as cleanup:
        directory = os.open(CHECKOUT_ROOT, flags)
        cleanup.callback(os.close, directory)
        for component in parts[:-1]:
            directory = os.open(component, flags, dir_fd=directory)
            cleanup.callback(os.close, directory)
        yield directory


@contextmanager
def _source_file(directory: int, name: str, *, writable: bool = False) -> Iterator[BinaryIO]:
    """Validate the opened inode before content access; FIFOs must never block."""
    access = os.O_RDWR if writable else os.O_RDONLY
    descriptor = os.open(name, access | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=directory)
    try:
        metadata = os.fstat(descriptor)
        if not stat.S_ISREG(metadata.st_mode) or metadata.st_nlink != 1:
            raise ValueError("source must be a regular file with exactly one hard link")
        # The descriptor remains owned here even when fdopen or stream close fails.
        with os.fdopen(descriptor, "r+b" if writable else "rb", closefd=False) as source:
            yield source
    finally:
        os.close(descriptor)


def _check_spdx(lines: list[str]) -> bool:
    """Checks if the SPDX line is present in the first lines of a file."""
    for line in lines[:3]:
        if SPDX_LINE in line:
            return True
    return False


def _with_header(lines: list[str], comment_prefix: str) -> bytes:
    """Insert a header without translating existing newlines or joining a shebang."""
    spdx_header = f"{comment_prefix} {SPDX_LINE}\n"
    if lines and lines[0].startswith("#!"):
        if not lines[0].endswith(("\n", "\r")):
            lines[0] += "\n"
        lines.insert(1, spdx_header)
    else:
        lines.insert(0, spdx_header)
    return "".join(lines).encode("utf-8")


def _process_file(file_path: Path, comment_prefix: str) -> bool:
    """Read first, then repair only the same unchanged, independently linked inode."""
    parts = _relative_parts(file_path)
    with _parent_directory(parts) as directory:
        with _source_file(directory, parts[-1]) as source:
            original = source.read()
            original_stat = os.fstat(source.fileno())
        # Unlike str.splitlines(), universal-newline reads keep shebang controls intact.
        with io.StringIO(original.decode("utf-8"), newline="") as text:
            lines = text.readlines()
        if _check_spdx(lines):
            return False
        updated = _with_header(lines, comment_prefix)
        with _source_file(directory, parts[-1], writable=True) as destination:
            metadata = os.fstat(destination.fileno())
            if not os.path.samestat(original_stat, metadata) or destination.read() != original:
                raise ValueError("source changed before repair; retry with the current file")
            destination.seek(0)
            if destination.write(updated) != len(updated):
                raise OSError("incomplete SPDX header write")
            destination.truncate()
            destination.flush()
    return True


def check_spdx(file_paths: list[str]) -> int:
    """Checks and fixes SPDX license headers in given files."""
    failed_or_fixed = False

    for file_path in file_paths:
        path = Path(file_path)
        comment_prefix = COMMENT_STYLES.get(path.suffix)
        if comment_prefix is None:
            print(f"Skipping {path} (unknown file type)")
            continue
        try:
            if _process_file(path, comment_prefix):
                failed_or_fixed = True
                print(f"Fixed SPDX line in {path}")
        except (OSError, ValueError) as error:
            failed_or_fixed = True
            print(f"Error processing file {path}: {error}", file=sys.stderr)
    return 1 if failed_or_fixed else 0


def main(argv: Sequence[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("filenames", nargs="*")
    args = parser.parse_args(argv)
    return check_spdx(args.filenames)


if __name__ == "__main__":
    raise SystemExit(main())
