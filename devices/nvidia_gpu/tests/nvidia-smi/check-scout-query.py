#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
"""Checks nvidia-smi output as NICo's Scout parses it.

SCOUT is the output of Scout's exact --query-gpu command; IDENTITY is
uuid,pci.bus_id,platform.gpu_fabric_guid for the same GPUs; INVENTORY is the
NVLink switch's compute node entry for the tray. Each Scout row must parse
with numeric platform fields, as Scout's deserializer requires; each GPU's
fabric GUID must be the FNV-64a hash of its UUID, which is the PDI the mock
NVML reports; and the GPUs must be the ones the switch inventory lists, by
place, module ID and fabric GUID.
"""
import csv
import json
import sys

SCOUT_COLUMNS = 14
NUMERIC = {"slot_number": 9, "tray_index": 10, "host_id": 11, "module_id": 12}


def fnv64a(text):
    value = 0xCBF29CE484222325
    for byte in text.encode():
        value ^= byte
        value = (value * 0x100000001B3) & 0xFFFFFFFFFFFFFFFF
    return value


def rows(path):
    with open(path, newline="") as handle:
        return [[cell.strip() for cell in row] for row in csv.reader(handle) if row]


def check(scout, identity, node):
    failures = []
    expected = {gpu["module_id"]: gpu["uid"] for gpu in node["gpus"]}
    if len(scout) != len(expected):
        failures.append(f"Scout query rows\n  expected: {len(expected)}\n  actual: {len(scout)}")
    place = [node["chassis_serial"], str(node["slot_number"]), str(node["tray_index"]), str(node["host_id"])]
    guids = {}
    for row in scout:
        if len(row) != SCOUT_COLUMNS:
            failures.append(f"Scout query columns\n  expected: {SCOUT_COLUMNS}\n  actual: {len(row)}\n  row: {row}")
            continue
        for name, column in NUMERIC.items():
            if not row[column].isdigit():
                failures.append(f"non-numeric {name}\n  bus id: {row[7]}\n  actual: {row[column]}")
        if row[8:12] != place:
            failures.append(f"GPU place differs from the switch inventory\n  bus id: {row[7]}\n"
                            f"  expected: {place}\n  actual: {row[8:12]}")
        module = int(row[12]) if row[12].isdigit() else None
        if expected.get(module) != row[13]:
            failures.append(f"GPU is not in the switch inventory\n  bus id: {row[7]}\n  module id: {row[12]}\n"
                            f"  expected uid: {expected.get(module)}\n  actual fabric GUID: {row[13]}")
        guids[row[7]] = row[13]
    for uuid, bus_id, guid in identity:
        want = f"0x{fnv64a(uuid):016x}"
        if guid != want or guids.get(bus_id) != want:
            failures.append(
                f"GPU fabric GUID is not the PDI\n  uuid: {uuid}\n  bus id: {bus_id}\n"
                f"  expected: {want}\n  actual: {guid} (Scout query: {guids.get(bus_id)})")
    return failures, guids


def main(scout_path, identity_path, inventory_path):
    with open(inventory_path) as handle:
        node = json.load(handle)
    failures, guids = check(rows(scout_path), rows(identity_path), node)
    for failure in failures:
        print(failure, file=sys.stderr)
    if failures:
        return 1
    for bus_id, guid in sorted(guids.items()):
        print(f"{bus_id} fabric GUID {guid}: in the switch inventory")
    return 0


if __name__ == "__main__":
    if len(sys.argv) != 4:
        print("usage: check-scout-query.py SCOUT IDENTITY INVENTORY", file=sys.stderr)
        sys.exit(2)
    sys.exit(main(*sys.argv[1:]))
