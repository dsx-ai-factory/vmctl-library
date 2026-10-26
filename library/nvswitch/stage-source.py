#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
"""Stage the NVLink switch tray's sources, with no host compiler or image builder."""
from pathlib import Path
import shutil
import sys
import tempfile

NVSWITCH = Path(__file__).resolve().parent
FILES = ('provision.sh', 'build-nvos-sim.sh', 'Containerfile', 'source.env',
         'defaults.env', 'nvos-sim.service', 'sshd-nvos.conf', 'first-boot.sh',
         'configure-management.sh')
CRATE_FILES = ('Cargo.toml', 'Cargo.lock.patch')
CRATE_TREES = ('src', 'tests')


def stage(recipe):
    with tempfile.TemporaryDirectory(prefix='.source-', dir=recipe) as directory:
        inputs = Path(directory) / 'inputs'
        inputs.mkdir()
        for name in FILES:
            shutil.copy2(NVSWITCH / name, inputs / name)
        crate = inputs / 'nvos-sim'
        crate.mkdir()
        for name in CRATE_FILES:
            shutil.copy2(NVSWITCH / 'nvos-sim' / name, crate / name)
        for name in CRATE_TREES:
            shutil.copytree(NVSWITCH / 'nvos-sim' / name, crate / name)
        previous = recipe / 'inputs'
        if previous.exists():
            shutil.rmtree(previous)
        inputs.rename(previous)


if __name__ == '__main__':
    try:
        stage(Path(sys.argv[1]))
    except (OSError, IndexError, shutil.Error) as error:
        print(f'cannot stage NVLink switch source inputs: {error}', file=sys.stderr)
        sys.exit(1)
