<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Board power controller changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/board_power_controller/vMAJOR.MINOR.PATCH`.

## [Unreleased]

## [0.1.0] - 2026-12-15

The date is release-note preparation. Publication time is recorded by the tag.

### Compatibility and use

- Build/test Core baseline: `c358830cc9afaa9cdaed0fd4c7c54746df0e3b52`,
  recorded by `deps/vmctl` in this source snapshot. This identifies the tested SDK
  source; it does not claim a broader Core version range or guest acceptance.
- Use the entire `devices/board_power_controller/v0.1.0` repository snapshot, including its
  shared sources and Core pin. See [device release consumption](../../docs/device-releases.md)
  for checkout/build instructions, runtime requirements and mixing device versions.

### Added

- Board-level power control for compute, DPU, and DPU BMC attachments while the host BMC
  remains available.
- Acknowledged power-off and ordered power-on phases with failure reporting through the
  management PCI function.
- Configurable control of one to eight target VMs, alongside the original board wiring,
  with device-owned full-cycle execution.

- Concurrent cycle requests join one operation, and repeats share its result for
  65 seconds. The BMC can retain successful cycle identity across service restarts;
  guest readiness remains separate. See [cycle semantics](README.md).

### Known limitations

- Power-on acknowledgement is separate from guest readiness.
- This is a source release. Its tag annotation records qualification evidence;
  this entry does not establish guest/runtime compatibility.
