#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Verify that the managed host has no direct native Ethernet attachment."""
import json
import subprocess
import sys

prefix = sys.argv[1] if len(sys.argv) > 1 else "cx9-ecpf"
result = {}
for role in ("control", "host", "peer"):
    data = json.loads(subprocess.check_output(["vm", "inspect", prefix + "-" + role]))
    devices = data["devices"]
    assert len(devices) == 1, (role, "expected one native device")
    uplinks = [nic["network_name"] for nic in data["nics"] if nic.get("native_device")]
    assert uplinks == ([] if role == "host" else [prefix + "-wire"]), (role, uplinks)
    assert devices[0]["port"] == ("ecpf" if role == "control" else "host")
    result[role] = {key: devices[0][key] for key in ("device_id", "port", "library")}
    result[role]["native_uplinks"] = uplinks
assert result["control"]["device_id"] == result["host"]["device_id"]
assert result["peer"]["device_id"] != result["host"]["device_id"]
print(json.dumps(result, indent=2))
print("PASS: ECPF owns managed Ethernet; host has no direct native uplink")
