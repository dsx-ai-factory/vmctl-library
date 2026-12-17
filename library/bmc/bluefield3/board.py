# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Describe a stock BlueField BMC and the corresponding DPU attachment ports."""
from pathlib import Path


def board(flash_dir, index, image_tag, nics, network, rshim, fru, mctp):
    flash_dir = Path(flash_dir)
    bmc = {
        'board': {'type': 'bluefield3-bmc', 'options': {'fmc-model': 'mx66u51235f'}},
        'firmware': str(flash_dir / 'firmware.mtd'),
        'image': {'tag': image_tag, 'build': {'path': str(flash_dir / str(index))}},
        'nics': nics, 'allow_egress': False,
        'devices': {
            'rshim': {'source': rshim, 'port': 'host', 'network': network},
            'fru': {'source': fru, 'port': 'fru'},
            'ipmb': {'source': fru, 'port': 'ipmb'},
            'bios-settings': {'source': mctp, 'port': 'bios'},
            'mctp': {'source': mctp, 'port': 'ncsi'},
        },
    }
    return bmc, {
        'rshim': {'source': rshim, 'port': 'chip'},
        'mctp-boot': {'source': mctp, 'port': 'boot'},
    }
