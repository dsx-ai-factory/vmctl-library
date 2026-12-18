#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Apply VM integration to checksum-pinned upstream source fetched at build time.

Only NVIDIA-authored additions and edit locations are stored here. Upstream
context and removed source remain in the external dependency. The resulting
source retains its upstream license; this script does not relicense it.
"""
import argparse
import hashlib
from pathlib import Path

# Each edit replaces a zero-based, half-open line range. Exact whole-file
# hashes make changed or already-transformed upstream input fail closed.
EDITS = {'mkosi.postinst.chroot': ('20f6a2c2e0430bb634357c392b13d7f9316cc9205b1223ee25d698c4cef5a950',
                           [(13,
                             15,
                             ['# vmctl lab: physical GPU packages and services are not '
                              'installed.\n',
                              'NV_PACKAGES="mft"\n']),
                            (19, 29, []),
                            (82, 84, []),
                            (95,
                             95,
                             ['# vmctl lab: enable networking on the DHCP-connected hosts.\n',
                              'systemctl enable systemd-networkd systemd-resolved\n',
                              '\n']),
                            (102, 106, ['for bin in /opt/forge/forge-scout\n']),
                            (115, 119, ['for bin in /opt/forge/forge-scout\n']),
                            (127, 135, []),
                            (137, 138, ['for mod in mlx5_ib.ko.zst\n'])])}


def prepare(root):
    """Validate every pinned input before changing any file."""
    outputs = {}
    for name, (digest, edits) in EDITS.items():
        path = root / name
        data = path.read_bytes()
        actual = hashlib.sha256(data).hexdigest()
        if actual == "3fc18f10da8dfd6f14ffc6ebde6466d869b8e612f9fcb87da24c1fb127c0b8e1":
            # v2.4.1 adds three cloud-init configuration lines after line 71.
            edits = [(start + 3, stop + 3, replacement) if start >= 71
                     else (start, stop, replacement) for start, stop, replacement in edits]
        elif actual != digest:
            raise ValueError(f"unsupported upstream source: {name}; update the pin and transformation together")
        lines = data.decode().splitlines(keepends=True)
        for start, stop, replacement in reversed(edits):
            lines[start:stop] = replacement
        outputs[path] = "".join(lines).encode()
    for path, data in outputs.items():
        path.write_bytes(data)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="directory containing the pinned upstream files")
    prepare(parser.parse_args().source)
