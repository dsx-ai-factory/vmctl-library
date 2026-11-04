#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Native mlx5 preparation shared by the direct SDK and OVS labs."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time

def run(*args):
    return subprocess.run(args, check=True, text=True, stdout=subprocess.PIPE,
                          stderr=subprocess.PIPE).stdout.strip()

def pci_address():
    matches = []
    for path in Path("/sys/bus/pci/devices").iterdir():
        vendor = path / "vendor"
        if vendor.exists() and vendor.read_text().strip() == "0x15b3":
            if (path / "device").read_text().strip() == "0xa2dc":
                matches.append(path.name)
    if len(matches) != 1:
        raise ValueError(f"expected one DPU PF (15b3:a2dc); found {matches}")
    return matches[0]

def activate_ports(pci):
    # switchdev creates representors under temporary names; wait for udev renames
    # before taking the interface snapshot used for ip-link operations.
    run("udevadm", "settle", "--timeout=30")
    for path in (Path("/sys/bus/pci/devices") / pci / "net").iterdir():
        run("ip", "link", "set", "dev", path.name, "up")

def prepare_device():
    pci = pci_address()
    run("modprobe", "--ignore-install", "mlx5_ib")
    mode = run("devlink", "dev", "eswitch", "show", f"pci/{pci}")
    if "mode legacy" in mode:
        run("devlink", "dev", "param", "set", f"pci/{pci}", "name",
            "flow_steering_mode", "value", "dmfs", "cmode", "runtime")
        run("devlink", "dev", "eswitch", "set", f"pci/{pci}", "mode", "switchdev")
    elif "mode switchdev" not in mode:
        raise ValueError(f"unexpected eSwitch mode: {mode}")
    steering = run("devlink", "dev", "param", "show", f"pci/{pci}", "name", "flow_steering_mode")
    if not re.search(r"value\s+dmfs\b", steering):
        raise ValueError(f"expected kernel steering dmfs for {pci}; got {steering}")
    activate_ports(pci)
    run("sysctl", "-w", "vm.nr_hugepages=512")
    actual = int(Path("/proc/sys/vm/nr_hugepages").read_text())
    if actual < 512:
        raise ValueError(f"expected 512 hugepages; reserved {actual}")
    return pci
