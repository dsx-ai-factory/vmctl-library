<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# mlx5 device changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/mlx5/vMAJOR.MINOR.PATCH`.

## [Unreleased]

### Added

- Software NIC and DPU frontend with host PF/VF allocation, native representors, and
  documented Ethernet SF support.
- Experimental InfiniBand HCA entrypoint and virtual cable within this device module.
- Device-specific firmware and shared packet-action integration.

### Known limitations

- Support is limited to the configurations and behavior documented in README.md and the
  standalone guides.
- InfiniBand remains experimental; hardware throughput, latency, and full adapter
  equivalence are outside its acceptance scope.
- Exact-candidate build and runtime qualification remain pending.
