<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# RShim device changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/rshim/vMAJOR.MINOR.PATCH`.

## [Unreleased]

### Added

- BlueField-3 register/FIFO model, TMFIFO codec, and native frontend for console,
  Ethernet, reset, and boot transport.
- BFB boot-stream handling and managed EFI handoff to a guest disk.
- Optional bulk boot DMA extension requiring a patched userspace daemon and Linux VFIO.

### Known limitations

- Source builds require preparation of the ARM64 loader as documented in README.md.
- Historical stock-daemon and provisioning results do not qualify a new release
  candidate.
