#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Prepare the customer-fetched iPXE driver without storing upstream source."""

import argparse
import hashlib
from pathlib import Path
import re
import sys

SOURCE_SHA256 = "5478d6e8637a4398242f1abf1311be18be456e4efcea817ea518846791bcc90f"

# NVIDIA-authored registration selected only after a successful NODNIC probe.
NODNIC_DRIVER = """
static struct pci_driver golan_nodnic_driver = {
    .ids = golan_nics,
    .id_count = sizeof(golan_nics) / sizeof(golan_nics[0]),
    .probe = golan_probe,
    .remove = flexboot_nodnic_remove,
};

"""


def replace_once(source, pattern, replacement, operation):
    result, count = re.subn(pattern, replacement, source, flags=re.MULTILINE)
    if count != 1:
        raise ValueError(f"cannot prepare iPXE driver: {operation}: expected 1 match, found {count}")
    return result


def prepare(data):
    actual = hashlib.sha256(data).hexdigest()
    if actual != SOURCE_SHA256:
        raise ValueError(f"cannot prepare iPXE driver: expected source SHA-256 {SOURCE_SHA256}, actual {actual}")
    source = data.decode("utf-8")
    source = replace_once(
        source, r"(?=^static int golan_probe\s*\()",
        "static struct pci_driver golan_nodnic_driver;\n\n",
        "declare per-device NODNIC driver")
    source = replace_once(
        source, r"^([ \t]*rc[ \t]*=[ \t]*flexboot_nodnic_probe[ \t]*\([^\n]*;)[ \t]*$",
        r"\1\n\t\tif (rc == 0)\n\t\t\tpci->driver = &golan_nodnic_driver;",
        "select NODNIC cleanup after successful probe")
    source = replace_once(
        source, r"^static void golan_remove\s*\([^)]*\)\s*\{[\s\S]*?^\}\n",
        "", "remove capability-dependent cleanup")
    source = replace_once(
        source, r"(?=^struct pci_driver golan_driver\b)",
        NODNIC_DRIVER, "register NODNIC cleanup")
    return replace_once(
        source, r"(\.remove[ \t]*=[ \t]*)golan_remove([ \t]*,)",
        r"\1golan_remove_normal\2", "retain normal cleanup").encode("utf-8")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="downloaded iPXE golan.c")
    args = parser.parse_args()
    args.source.write_bytes(prepare(args.source.read_bytes()))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError) as error:
        print(error, file=sys.stderr)
        sys.exit(1)
