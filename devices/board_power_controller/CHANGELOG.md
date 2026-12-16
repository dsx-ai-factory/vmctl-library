<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Board power controller changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/board_power_controller/vMAJOR.MINOR.PATCH`.

## [Unreleased]

### Added

- Board-level power control for compute, DPU, and DPU BMC attachments while the host BMC
  remains available.
- Acknowledged power-off and ordered power-on phases with failure reporting through the
  management PCI function.
- Configurable control of one to eight target VMs, alongside the original board wiring,
  with device-owned full-cycle execution.

### Known limitations

- Power-on acknowledgement is separate from guest readiness.
- Exact-candidate build and runtime qualification remain pending.
