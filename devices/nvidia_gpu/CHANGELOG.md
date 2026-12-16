<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Simulated NVIDIA GPU changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/nvidia_gpu/vMAJOR.MINOR.PATCH`.

## [Unreleased]

### Added

- Four simulated GB200 PCI functions and a guest stub driver.
- Identity and fabric state exchanged with the simulated NVLink switch tray through a
  managed uplink.

### Known limitations

- The model provides no compute or GPU memory and creates no GPU character devices.
- Exact-candidate build and runtime qualification remain pending.
