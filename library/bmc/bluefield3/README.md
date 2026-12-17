<!-- SPDX-License-Identifier: MIT -->
<!-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved. -->

# BlueField-3 DPU BMC

This recipe prepares the stock NVIDIA BF-26.04-8 boot flash and a writable
flash image for each emulated BMC. The writable overlay contains the RShim
large-write and download adaptations, the BFB writer, and the BIOS settings
service. A BMC factory reset erases this writable overlay.
The BIOS attributes and accelerated RShim download path disappear until the
prepared writable flash is restored.

From this directory, with Go, Packer, squashfs-tools (tested with 4.6.1), mtd-utils, qemu-img,
and vmctl available, supply the firmware package or matching raw flash file.
Choose an output directory outside the checkout.

```sh
python3 prepare-stock-bmc.py "$FIRMWARE" "$OUTPUT" 1
vm build --tag library/bluefield3-bmc:bf-26.04-8-board1 "$(realpath "$OUTPUT/1")"
```

The last argument to the preparation script is the board count (1–7). Each
numbered context seeds the management MAC for its board, starting at
`02:00:00:01:00:01`. Keep the generated `firmware.mtd` alongside the
numbered contexts.

Use `board.py` to construct the BMC VM specification and peer DPU attachments.
Pass the flash directory, board index, image tag, BMC NICs, TMFIFO network,
and the three stack device names in RShim, FRU, MCTP order. Each board needs
its own instances of `rshim`, `bluefield-fru`, and `bluefield-mctp`. Configure
RShim for USB with a 128 KiB boot FIFO and supply board-specific FRU
identifiers and an MCTP UUID. Use the seeded management MAC on the BMC NIC
and FRU. The helper connects RShim, FRU/IPMB, NC-SI, and BIOS settings to
the BMC and connects the RShim chip and MCTP boot ports to the DPU.

The recipe uses the vendor `fw_setenv`. This model does not implement or verify
eMMC or NVMe disk erasure.
