#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Stage mlx5/BF4/CX9 plus shared sources for the native module-scoped builder."""
import argparse
import importlib.util
import os
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location('workspace', ROOT / 'scripts/source-workspace.py')
workspace = importlib.util.module_from_spec(spec)
spec.loader.exec_module(workspace)


def stage(device, core, destination):
    core = core.resolve()
    if not (core / 'go.mod').is_file():
        raise ValueError('Core source must contain go.mod')
    if device != 'mlx5' and not (core / 'pkg/device/firmware').is_dir():
        raise ValueError('Core must provide pkg/device/firmware; the current repository pin lacks this prerequisite')
    if device != 'mlx5' and 'func (s *Setup) BAR64' not in (core / 'pkg/device/native/setup.go').read_text():
        raise ValueError('Core must provide native.Setup.BAR64 for the BF4 SF BAR')
    if device in ("bf4", "connectx9"):
        subprocess.run([sys.executable, str(ROOT / "devices/mlx5/shared/dpalibrary/prepare.py")], check=True)
    sources = [(ROOT / 'devices' / device, ''), (ROOT / 'devices/mlx5/shared', 'deps/mlx5/'),
               (ROOT / 'devices/mlx5/docaflow', 'docaflow/')]
    destination = destination.resolve()
    if any(destination.is_relative_to(source.resolve()) or source.resolve().is_relative_to(destination)
           for source, _ in sources) or destination == ROOT:
        raise ValueError('staging destination overlaps source trees')
    files = {}
    for source, prefix in sources:
        for path in source.rglob('*'):
            if not prefix and device == 'mlx5' and path.relative_to(source).parts[0] in ('shared', 'docaflow'):
                continue
            if any(p in ('.git', '__pycache__', '.state', '.work') for p in path.relative_to(source).parts):
                continue
            if path.is_symlink():
                raise ValueError(f'source symlinks are not supported: {path}')
            if path.is_file():
                files[prefix + path.relative_to(source).as_posix()] = path
    files["docaflow/LICENSE"] = ROOT / "LICENSE"
    workspace.materialize(destination, files)
    p = destination / 'go.mod'
    module = p.read_text().replace('../mlx5/shared', './deps/mlx5').replace('=> ./shared', '=> ./deps/mlx5')
    module = module.replace('../mlx5/docaflow', './docaflow').replace('../../deps/vmctl', os.path.relpath(core, destination))
    p.write_text(module)
    return destination / 'cmd' / ('mlx5-direct' if device == 'mlx5' else device)


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('device', choices=('mlx5', 'bf4', 'connectx9'))
    p.add_argument('--core', required=True, type=Path)
    p.add_argument('--output', type=Path)
    args = p.parse_args()
    try:
        print(stage(args.device, args.core, args.output or ROOT / 'build' / args.device))
    except (OSError, ValueError) as e:
        p.exit(1, f'{e}\n')
