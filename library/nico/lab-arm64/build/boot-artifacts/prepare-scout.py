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
                             ["# vmctl lab: the simulated GB200 GPUs replace NVIDIA's driver, NVML "
                              'and GPU\n',
                              "# services. NVIDIA's open driver would bind the simulated functions "
                              'and fail\n',
                              "# to boot their firmware, so the lab installs the simulated GPU's "
                              'stub driver,\n',
                              "# also named nvidia, Mokka's mock NVML and NVIDIA's unmodified "
                              'nvidia-smi.\n',
                              '# DCGM, the fabric manager and IMEX need real GPUs and are left '
                              'out. MFT is\n',
                              '# not GPU software and is installed as NICo does.\n',
                              'NV_PACKAGES="mft"\n']),
                            (19, 29, []),
                            (31,
                             31,
                             ['VMCTL_GPU=/build-output/vmctl-nvidia-gpu\n',
                              'for kern_ver in $(ls -1 /usr/lib/modules)\n',
                              'do\n',
                              '  rm -rf /tmp/vmctl-nvidia-gpu-kmod\n',
                              '  cp -a ${VMCTL_GPU}/kmod /tmp/vmctl-nvidia-gpu-kmod\n',
                              '  make -C /usr/lib/modules/${kern_ver}/build '
                              'M=/tmp/vmctl-nvidia-gpu-kmod modules\n',
                              '  install -d /usr/lib/modules/${kern_ver}/updates/dkms\n',
                              '  zstd -q -f /tmp/vmctl-nvidia-gpu-kmod/nvidia.ko -o '
                              '/usr/lib/modules/${kern_ver}/updates/dkms/nvidia.ko.zst\n',
                              '  depmod ${kern_ver}\n',
                              'done\n',
                              'rm -rf /tmp/vmctl-nvidia-gpu-kmod\n',
                              'cp -a ${VMCTL_GPU}/root/. /\n',
                              'ldconfig\n',
                              'systemctl enable vmctl-nvidia-gpu-profile\n',
                              '\n']),
                            (82,
                             84,
                             ['# vmctl lab: IMEX and the fabric manager are not installed (see '
                              'above).\n']),
                            (95,
                             95,
                             ["# vmctl lab: the lab's DHCP network needs networkd and resolved "
                              'enabled.\n',
                              'systemctl enable systemd-networkd systemd-resolved\n',
                              '\n']),
                            (103,
                             106,
                             ['           /usr/bin/nvidia-smi \\\n',
                              '           /usr/local/bin/nvidia-gpu-tray\n']),
                            (116, 119, ['           /usr/bin/nvidia-smi\n']),
                            (127,
                             131,
                             ['# vmctl lab: nvidia-smi must load the mock NVML; there are no '
                              'NVIDIA driver\n',
                              '# packages whose versions could disagree.\n',
                              "if ! ldconfig -p | grep -q 'libnvidia-ml.so.1 '\n"]),
                            (132,
                             133,
                             ['  echo "ERROR: Missing libnvidia-ml.so.1, nvidia-smi will not '
                              'run"\n'])])}


def prepare(root):
    """Validate every pinned input before changing any file."""
    outputs = {}
    for name, (digest, edits) in EDITS.items():
        path = root / name
        data = path.read_bytes()
        if hashlib.sha256(data).hexdigest() != digest:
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
