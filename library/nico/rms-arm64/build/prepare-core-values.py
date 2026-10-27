#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
"""Prepare NICo core values as the parent image does, then add RMS.

Installed in place of /usr/local/libexec/vm-nico-prepare-core-values. The
control plane regenerates its core values from scratch whenever it applies
the VM's topology, so the RMS settings are added on every preparation rather
than once at image build.
"""
import os
from pathlib import Path
import subprocess
import sys

import yaml

LAYER = Path(os.environ.get("VM_NICO_RMS_LAYER_DIR", "/usr/share/nico/rms"))
BASE = Path(os.environ.get(
    "VM_NICO_RMS_BASE_PREPARE_COMMAND",
    "/usr/local/libexec/vm-nico-prepare-core-values.base"))


def main(argv):
    if len(argv) != 6:
        print(f"usage: {argv[0]} SOURCE_VALUES OUTPUT_VALUES REGISTRY TAG ARCHITECTURE",
              file=sys.stderr)
        return 2
    result = subprocess.run([sys.executable, str(BASE), *argv[1:]], check=False)
    if result.returncode != 0:
        return result.returncode
    sys.path.insert(0, str(LAYER))
    import rms_values  # pylint: disable=import-outside-toplevel
    domain = (LAYER / "switch-dns-domain").read_text(encoding="utf-8").strip()
    return rms_values.main(
        [argv[0], "core", argv[2], str(LAYER / "site-config.toml"), domain])


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv))
    except (OSError, ValueError, yaml.YAMLError) as error:
        print(f"cannot prepare NICo core values for RMS\n  "
              f"{str(error).replace(chr(10), chr(10) + '  ')}", file=sys.stderr)
        sys.exit(1)
