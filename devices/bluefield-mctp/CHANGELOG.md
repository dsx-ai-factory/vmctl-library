<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Experimental BlueField MCTP device changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/bluefield-mctp/vMAJOR.MINOR.PATCH`.

## [Unreleased]

## [0.1.0] - 2026-12-15

The date is release-note preparation. Publication time is recorded by the tag.

### Compatibility and use

- Build/test Core baseline: `c358830cc9afaa9cdaed0fd4c7c54746df0e3b52`,
  recorded by `deps/vmctl` in this source snapshot. This identifies the tested SDK
  source; it does not claim a broader Core version range or guest acceptance.
- Use the entire `devices/bluefield-mctp/v0.1.0` repository snapshot, including its
  shared sources and Core pin. See [device release consumption](../../docs/device-releases.md)
  for checkout/build instructions, runtime requirements and mixing device versions.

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
- Historical acceptance results retain their original revision scope. Qualification
  evidence for this source release is recorded in its tag annotation.
