#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
"""Checks nvidia-smi output as NICo's Scout parses it.

Reads two CSV files: SCOUT, the output of Scout's exact --query-gpu command,
and IDENTITY, uuid,pci.bus_id,platform.gpu_fabric_guid for the same GPUs.
Each Scout row must parse with numeric platform fields, as Scout's
deserializer requires, and each GPU's fabric GUID must be the FNV-64a hash of
its UUID, which is the PDI the mock NVML reports.
"""
import csv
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


def main(scout_path, identity_path, expected_gpus):
    failures = []
    scout = rows(scout_path)
    if len(scout) != expected_gpus:
        failures.append(f"Scout query rows\n  expected: {expected_gpus}\n  actual: {len(scout)}")
    guids = {}
    modules = set()
    for row in scout:
        if len(row) != SCOUT_COLUMNS:
            failures.append(f"Scout query columns\n  expected: {SCOUT_COLUMNS}\n  actual: {len(row)}\n  row: {row}")
            continue
        for name, column in NUMERIC.items():
            if not row[column].isdigit():
                failures.append(f"non-numeric {name}\n  bus id: {row[7]}\n  actual: {row[column]}")
        if row[12].isdigit():
            modules.add(int(row[12]))
        guids[row[7]] = row[13]
    if modules and min(modules) < 1:
        failures.append(f"module ids must start at 1\n  actual: {sorted(modules)}")
    for uuid, bus_id, guid in rows(identity_path):
        expected = f"0x{fnv64a(uuid):016x}"
        if guid != expected or guids.get(bus_id) != expected:
            failures.append(
                f"GPU fabric GUID is not the PDI\n  uuid: {uuid}\n  bus id: {bus_id}\n"
                f"  expected: {expected}\n  actual: {guid} (Scout query: {guids.get(bus_id)})")
    if len(set(guids.values())) != len(guids):
        failures.append(f"GPUs share a fabric GUID\n  actual: {guids}")
    for failure in failures:
        print(failure, file=sys.stderr)
    if failures:
        return 1
    for bus_id, guid in sorted(guids.items()):
        print(f"{bus_id} fabric GUID {guid}")
    return 0


if __name__ == "__main__":
    if len(sys.argv) != 4:
        print("usage: check-scout-query.py SCOUT IDENTITY GPUS", file=sys.stderr)
        sys.exit(2)
    sys.exit(main(sys.argv[1], sys.argv[2], int(sys.argv[3])))
