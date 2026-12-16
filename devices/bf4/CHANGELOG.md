<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# BF4 Weave device changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/bf4/vMAJOR.MINOR.PATCH`.

## [Unreleased]

## [0.1.0] - 2026-12-15

The date is release-note preparation. Publication time is recorded by the tag.

### Compatibility and use

- Build/test Core baseline: `c358830cc9afaa9cdaed0fd4c7c54746df0e3b52`,
  recorded by `deps/vmctl` in this source snapshot. This identifies the tested SDK
  source; it does not claim a broader Core version range or guest acceptance.
- Use the entire `devices/bf4/v0.1.0` repository snapshot, including its
  shared sources and Core pin. See [device release consumption](../../docs/device-releases.md)
  for checkout/build instructions, runtime requirements and mixing device versions.

### Added

- Independent BF4 native frontend with device-specific identity, capabilities, and
  function resources.
- Shared mlx5 mechanisms and DOCA Flow packet actions for the documented Weave
  integration.

- Optional paired-host introspection provides read-only access to the paired host's
  DMA-readable RAM. It is disabled by default and requires matching attachment
  configuration, bus mastering, IOMMU mappings and owned crossing-key ranges.
  Host writes are unsupported. See [introspection](README.md#optional-paired-host-introspection).

### Fixed

- Ethernet frames exceeding posted receive-buffer capacity after VLAN stripping are
  dropped before guest DMA. The receive WQE is consumed and the error completion
  reports zero bytes; receive protection failures caught before DMA also report zero
  bytes. This shared-model fix applies to BF4 and ConnectX-9, including VF/SF children.
  RDMA and InfiniBand receive paths are unchanged.
  [#103](https://github.com/dsx-ai-factory/vmctl-library/pull/103)

### Known limitations

- Draft integration; full hardware compatibility and execution of vendor NIC firmware
  are outside the documented scope.
- The pinned Core includes the required firmware and BAR64 SDK APIs; CI tests this
  device against that pin. Guest/runtime qualification remains separate.
- Historical acceptance results retain their original revision scope. Qualification
  evidence for this source release is recorded in its tag annotation.
