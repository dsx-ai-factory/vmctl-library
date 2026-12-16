<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# RShim device changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/rshim/vMAJOR.MINOR.PATCH`.

## [Unreleased]

## [0.1.0] - 2026-12-15

The date is release-note preparation. Publication time is recorded by the tag.

### Compatibility and use

- Build/test Core baseline: `c358830cc9afaa9cdaed0fd4c7c54746df0e3b52`,
  recorded by `deps/vmctl` in this source snapshot. This identifies the tested SDK
  source; it does not claim a broader Core version range or guest acceptance.
- Use the entire `devices/rshim/v0.1.0` repository snapshot, including its
  shared sources and Core pin. See [device release consumption](../../docs/device-releases.md)
  for checkout/build instructions, runtime requirements and mixing device versions.

### Added

- BlueField-3 register/FIFO model, TMFIFO codec, and native frontend for console,
  Ethernet, reset, and boot transport.
- BFB boot-stream handling and managed EFI handoff to a guest disk.
- Optional bulk boot DMA extension requiring a patched userspace daemon and Linux VFIO.

- Experimental BMC USB boot channel (`usb_only`) exposes control transfers and bulk
  OUT boot traffic, with a configurable boot FIFO. See [USB scope](README.md#bmc-usb-boot-channel-experimental).

### Known limitations

- Full BlueField SoC firmware execution and boot-swap reset are unsupported; see
  [RShim feature scope](README.md).

- Source builds require preparation of the ARM64 loader as documented in [the device guide](README.md).
- Historical stock-daemon and provisioning results retain their original revision
  scope. Source release qualification evidence is recorded in the tag annotation.
