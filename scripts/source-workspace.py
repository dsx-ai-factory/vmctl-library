#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Assemble pinned sources for existing monorepo-oriented build workflows."""
import argparse
import fcntl
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

LIBRARY_ROOTS = (
    "devices/bf4", "devices/bluefield-fru", "devices/bluefield-mctp", "devices/board_power_controller", "devices/connectx9",
    "devices/mlx5", "devices/nvidia_gpu", "devices/power_reset_controller", "devices/rshim",
    "library/bmc", "library/dpu", "library/nico", "library/nvswitch",
)
EXAMPLE_ROOTS = ("examples/nico-local", "examples/dpf", "examples/bmc-redfish")
STATE = ".vmctl-source-workspace.json"


def inventory(root):
    """Include local edits and nonignored additions, but never recurse submodules."""
    result = subprocess.run(
        ["git", "-C", str(root), "ls-files", "-z", "--cached", "--others",
         "--exclude-standard"], check=True, stdout=subprocess.PIPE)
    files = {}
    for name in os.fsdecode(result.stdout).split("\0"):
        if not name:
            continue
        relative = Path(name)
        if relative.parts[0] in ("deps", ".git", ".source-workspace",
                                 ".source-workspace.lock", ".gitmodules"):
            continue
        path = root / relative
        if path.is_file():
            if not path.resolve().is_relative_to(root.resolve()):
                raise ValueError(f"source symlink escapes repository: {path}")
            files[relative.as_posix()] = path
    return files


def beneath(name, prefix):
    return name == prefix or name.startswith(prefix + "/")


def overlay(files, replacements, roots):
    # Replace owned trees completely so deleted legacy files cannot reappear.
    for name in list(files):
        if any(beneath(name, prefix) for prefix in roots):
            del files[name]
    for name, source in replacements.items():
        if any(beneath(name, prefix) for prefix in roots):
            files[name] = source


def plan(core, library, consumer, kind, scan=inventory):
    files = dict(scan(core))
    # Retire the former library locations even when an older Core has them.
    overlay(files, {}, ("shared/mlx5", "shared/firmware"))
    overlay(files, scan(library), LIBRARY_ROOTS)
    if kind == "examples":
        own = scan(consumer)
        overlay(files, own, EXAMPLE_ROOTS)
        files.update({name: path for name, path in own.items()
                      if beneath(name, "examples")})
    elif kind == "nico-netris":
        overlay(files, {}, ("examples/nico-netris",))
        files.update({"examples/nico-netris/" + name: path
                      for name, path in scan(consumer).items()})
    return files


def safe_target(destination, name):
    relative = Path(name)
    if relative.is_absolute() or ".." in relative.parts:
        raise ValueError(f"invalid workspace entry: {name}")
    path = destination / relative
    if not path.resolve().is_relative_to(destination.resolve()):
        raise ValueError(f"workspace entry escapes destination: {name}")
    return path


def materialize(destination, files):
    state = destination / STATE
    if destination.exists() and not state.is_file():
        raise ValueError(f"refusing to overwrite an unowned directory: {destination}")
    previous = json.loads(state.read_text()) if state.exists() else {"files": []}
    destination.mkdir(parents=True, exist_ok=True)
    for name, source in files.items():
        target = safe_target(destination, name)
        target.parent.mkdir(parents=True, exist_ok=True)
        if not target.exists() or target.read_bytes() != source.read_bytes():
            temporary = target.with_name(target.name + ".source-tmp")
            shutil.copyfile(source, temporary)
            temporary.replace(target)
        shutil.copymode(source, target)
    for name in set(previous["files"]) - files.keys():
        safe_target(destination, name).unlink(missing_ok=True)
    # Generated inputs, image outputs, and logs are deliberately preserved.
    hashes = {name: hashlib.sha256(source.read_bytes()).hexdigest()
              for name, source in files.items()}
    temporary = state.with_suffix(".tmp")
    temporary.write_text(json.dumps({"files": hashes}, indent=2) + "\n")
    temporary.replace(state)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--consumer", type=Path, required=True)
    parser.add_argument("--kind", choices=("library", "examples", "nico-netris"),
                        required=True)
    parser.add_argument("command", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    library = Path(__file__).resolve().parents[1]
    core = library / "deps/vmctl"
    consumer = args.consumer.resolve()
    for expected in (core / "go.mod", library / "library/dpu/build/Image.pkr.hcl"):
        if not expected.is_file():
            raise ValueError(
                f"missing source dependency: {expected}\n"
                "  hint: initialize the pinned submodules with "
                "git submodule update --init --recursive")
    destination = consumer / ".source-workspace"
    with (consumer / ".source-workspace.lock").open("w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        materialize(destination, plan(core, library, consumer, args.kind))
        cwd = destination
        if args.kind == "nico-netris":
            cwd /= "examples/nico-netris"
        command = args.command
        if command[:1] == ["--"]:
            command = command[1:]
        if not command:
            print(cwd)
            return
        environment = dict(os.environ, VMCTL_SOURCE_ROOT=str(destination))
        subprocess.run(command, cwd=cwd, env=environment, check=True)


if __name__ == "__main__":
    try:
        main()
    except subprocess.CalledProcessError as error:
        print(f"source workspace command failed (exit {error.returncode})",
              file=sys.stderr)
        sys.exit(error.returncode if error.returncode > 0 else 1)
    except (OSError, ValueError) as error:
        print(f"cannot prepare source workspace: {error}", file=sys.stderr)
        sys.exit(1)
