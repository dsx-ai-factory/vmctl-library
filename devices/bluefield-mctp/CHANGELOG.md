<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Experimental BlueField MCTP device changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/bluefield-mctp/vMAJOR.MINOR.PATCH`.

## [Unreleased]

### Added

- Single-packet MCTP discovery over SMBus with endpoint ID and UUID handling and
  selected NC-SI and NVIDIA OEM inventory queries.
- DPU boot-control attachment using the ArmPlatform SDK, MLNXBF04 ACPI device, and MMIO
  resources to report OS state to the BMC.
- Optional BIOS attachment with current and staged HostPrivilegeLevel and
  InternalCPUModel settings applied on a new DPU boot identity.

### Known limitations

- Requires a compatible pinned Core SDK and native QEMU runtime, plus an Arm KVM guest
  whose mlxbf-bootctl driver and userspace signal OS-up.
- Experimental scope excludes multi-packet MCTP, full NC-SI channel setup, and
  checkpointing. Endpoint ID assignment resets with the device.
- Modeled privilege and RShim access replies do not enforce access controls. Firmware
  inventory can be synthetic and does not measure running firmware or perform updates.
- The erase register stores request bytes only; disk erasure is unimplemented. Selected
  reply layouts and BMC interpretations still require live validation.
- Historical acceptance results do not qualify a new release candidate.
