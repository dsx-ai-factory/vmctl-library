<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Simulated NVIDIA GPU changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/nvidia_gpu/vMAJOR.MINOR.PATCH`.

## [Unreleased]

### Added

- Runtime fault injection for one GPU of a tray, without restarting the VM:
  `nvidia-gpu-tray fault set`, `fault clear` and `fault list`. A marker file
  in the tray's device storage fails the GPU and removing it clears the fault. The register block gains a health word and a health
  generation, announced by bit 0 of a new features word, and the guest stub
  driver a read-only `health` attribute and a `change` uevent. See
  [fault injection](FAULT.md).

### Changed

- The register ABI stays 3. The 0.1.0 stub driver binds this device but does
  not show health; this stub driver binds a 0.1.0 device and shows no
  `health` attribute there.
- The device declares device storage. A tray created from 0.1.0 must be
  recreated to use this package.

## [0.1.0] - 2026-12-15

The date is release-note preparation. Publication time is recorded by the tag.

### Compatibility and use

- Build/test Core baseline: `c358830cc9afaa9cdaed0fd4c7c54746df0e3b52`,
  recorded by `deps/vmctl` in this source snapshot. This identifies the tested SDK
  source; it does not claim a broader Core version range or guest acceptance.
- Use the entire `devices/nvidia_gpu/v0.1.0` repository snapshot, including its
  shared sources and Core pin. See [device release consumption](../../docs/device-releases.md)
  for checkout/build instructions, runtime requirements and mixing device versions.

### Added

- Four simulated GB200 PCI functions and a guest stub driver.
- Identity and fabric state exchanged with the simulated NVLink switch tray through a
  managed uplink.

- The guest stub kernel module is named `nvidia` and cannot coexist with the real
  NVIDIA driver. The `nvidia-gpu-tray inventory` tool emits switch inventory entries.
  See [guest driver](README.md#guest-driver) and [inventory](README.md#tray-inventory).

### Known limitations

- The model provides no compute or GPU memory and creates no GPU character devices.
- This is a source release. Its tag annotation records qualification evidence;
  this entry does not establish guest/runtime compatibility.
