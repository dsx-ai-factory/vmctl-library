#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Extract the checksum-pinned public FlexIO application library for embedding."""
import argparse
import hashlib
from pathlib import Path
import os
import subprocess
import tempfile
import urllib.request

ROOT = Path(__file__).resolve().parent
URL = 'https://linux.mellanox.com/public/repo/doca/3.3.0/ubuntu24.04/arm64/flexio-sdk_26.01.3154-1_arm64.deb'
PACKAGE_SHA256 = 'bf7114405344184fd3646c2245b8d5cfde141ebe0795299804a04c48e4c8ccd5'
LIBRARY_SHA256 = 'd738acc4a071e6366b1ba2c1570f18c5b81ceef3ceddfc54f182247f5167c2f1'
MEMBER = 'opt/mellanox/flexio/lib/cx9/libflexio-al-cp.so'


def verify(path, expected):
    if hashlib.sha256(path.read_bytes()).hexdigest() != expected:
        raise ValueError(f'checksum mismatch: {path}')


def prepare(package=None):
    target = ROOT / 'dpa/libflexio-al-cp.so'
    if target.is_file() and package is None:
        verify(target, LIBRARY_SHA256)
        return target
    with tempfile.TemporaryDirectory(prefix='flexio-embed-') as temporary:
        temporary = Path(temporary)
        if package is None:
            package = temporary / 'flexio-sdk.deb'
            with urllib.request.urlopen(URL, timeout=120) as response, package.open('wb') as out:
                while chunk := response.read(1024 * 1024):
                    out.write(chunk)
        verify(package, PACKAGE_SHA256)
        subprocess.run(['dpkg-deb', '--extract', str(package), str(temporary / 'sdk')], check=True)
        source = temporary / 'sdk' / MEMBER
        verify(source, LIBRARY_SHA256)
        target.parent.mkdir(parents=True, exist_ok=True)
        fd, name = tempfile.mkstemp(prefix='.library-', dir=target.parent)
        try:
            with os.fdopen(fd, 'wb') as out:
                out.write(source.read_bytes())
                os.fchmod(out.fileno(), 0o644)
            os.replace(name, target)
        finally:
            Path(name).unlink(missing_ok=True)
    return target


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--package', type=Path, help='use a local copy of the pinned public Debian package')
    args = parser.parse_args()
    print(prepare(args.package))
