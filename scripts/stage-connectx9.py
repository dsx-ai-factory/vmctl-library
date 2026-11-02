#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: Apache-2.0
"""Stage ConnectX-9 and its shared library in one vm device build module."""
import importlib.util
from pathlib import Path
import sys

spec = importlib.util.spec_from_file_location(
    "workspace", Path(__file__).with_name("source-workspace.py"))
workspace = importlib.util.module_from_spec(spec)
spec.loader.exec_module(workspace)

SHARED = "github.com/nvidia-dev/vmctl/shared/mlx5"


def collect(source, prefix=""):
    files = {}
    for path in source.rglob("*"):
        relative = path.relative_to(source)
        if any(part in (".git", ".work", ".state", "__pycache__")
               for part in relative.parts):
            continue
        if path.is_symlink():
            raise ValueError(f"source symlink is not allowed: {path}")
        if path.is_file():
            files[prefix + relative.as_posix()] = path
    return files


def stage(root, destination):
    device = root / "devices/connectx9"
    shared = root / "shared/mlx5"
    expected = f"replace {SHARED} => ../../shared/mlx5"
    module = (device / "go.mod").read_text()
    if module.count(expected) != 1:
        raise ValueError("ConnectX-9 shared module replacement is missing or ambiguous")
    if not (shared / "go.mod").is_file():
        raise ValueError(f"shared module is missing: {shared}")
    destination = destination.resolve()
    for source in (device, shared):
        if destination.is_relative_to(source.resolve()):
            raise ValueError("staging destination must be outside source modules")
    files = collect(device)
    files.update(collect(shared, "deps/mlx5/"))
    workspace.materialize(destination, files)
    (destination / "go.mod").write_text(
        module.replace(expected, f"replace {SHARED} => ./deps/mlx5"))
    return destination / "cmd/connectx9"


if __name__ == "__main__":
    root = Path(__file__).resolve().parents[1]
    try:
        print(stage(root, root / "build/connectx9"))
    except (OSError, ValueError) as error:
        print(f"cannot stage ConnectX-9: {error}", file=sys.stderr)
        sys.exit(1)
