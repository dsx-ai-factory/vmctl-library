<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# BF4 Weave device changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/bf4/vMAJOR.MINOR.PATCH`.

## [Unreleased]

### Added

- Independent BF4 native frontend with device-specific identity, capabilities, and
  function resources.
- Shared mlx5 mechanisms and DOCA Flow packet actions for the documented Weave
  integration.

### Known limitations

- Draft integration; full hardware compatibility and execution of vendor NIC firmware
  are outside the documented scope.
- A compatible Core SDK is required; reconcile the recorded dependency pin and staging
  prerequisites before qualifying a release.
- Historical acceptance results do not qualify a new release candidate.
