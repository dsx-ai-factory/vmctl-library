#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Run the candidate-owned device/support module suite for CI or release races."""
import argparse
from pathlib import Path
import subprocess
import sys

MODULES = (
    "devices/bluefield-fru", "devices/bluefield-mctp", "devices/mlx5/shared",
    "devices/mlx5/docaflow", "devices/mlx5", "devices/bf4", "devices/connectx9",
    "devices/nvidia_gpu", "devices/nvidia_gpu/tool", "devices/power_reset_controller",
    "devices/board_power_controller", "devices/rshim",
)


def run(root, race=False):
    flags = ["-race", "-count=1"] if race else []
    for module in MODULES:
        print(f"Testing {module} (race={race})", flush=True)
        subprocess.run(["go", "-C", str(root / module), "test", *flags, "./..."], check=True)
    if race:
        subprocess.run(["go", "-C", str(root / "devices/mlx5/shared"), "test", *flags,
                        "-tags", "connectx9", "./model", "./functionpeer"], check=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--race", action="store_true")
    args = parser.parse_args()
    try:
        run(Path(__file__).resolve().parents[1], args.race)
    except subprocess.CalledProcessError as error:
        print(f"Device suite failed: {error}", file=sys.stderr)
        return error.returncode or 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
