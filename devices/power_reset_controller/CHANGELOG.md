<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Power/reset controller changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/power_reset_controller/vMAJOR.MINOR.PATCH`.

## [Unreleased]

### Added

- Host lifecycle observation and managed chip power control through daemon-owned
  handles.
- Chip power-on after host startup or reset, with startup reconciliation and worker
  lifecycle cleanup.

### Known limitations

- This is event-driven power policy; a chip can remain off until the next host start or
  reset.
- Exact-candidate build and runtime qualification remain pending.
