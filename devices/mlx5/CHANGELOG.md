<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# mlx5 device changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/mlx5/vMAJOR.MINOR.PATCH`.

## [Unreleased]

## [0.1.0] - 2026-12-15

The date is release-note preparation. Publication time is recorded by the tag.

### Compatibility and use

- Build/test Core baseline: `c358830cc9afaa9cdaed0fd4c7c54746df0e3b52`,
  recorded by `deps/vmctl` in this source snapshot. This identifies the tested SDK
  source; it does not claim a broader Core version range or guest acceptance.
- Use the entire `devices/mlx5/v0.1.0` repository snapshot, including its
  shared sources and Core pin. See [device release consumption](../../docs/device-releases.md)
  for checkout/build instructions, runtime requirements and mixing device versions.

### Added

- Software NIC and DPU frontend with host PF/VF allocation, native representors, and
  documented Ethernet SF support.
- Experimental InfiniBand HCA entrypoint and virtual cable within this device module.
- Device-specific firmware and shared packet-action integration.
- Paired DPU uplinks share a discovery GUID and have distinct VHCA IDs. Guest-enabled
  `esw_multiport` negotiates a shared FDB and explicit sibling wire/SF forwarding;
  native OVS selects independent PCI functions or the primary's PF1 representor.
  [#100](https://github.com/dsx-ai-factory/vmctl-library/pull/100)
- Multiport LAG capability and command responses, including create/query/destroy and
  vport LAG, plus maximum general-2 capability answers for enabled host PF/VFs.
  [#100](https://github.com/dsx-ai-factory/vmctl-library/pull/100)
- HWS VLAN push/pop and VXLAN decapsulation, inner tunnel IP/port matching, and a
  1,048,576-slot STE budget with individual allocations bounded at 65,536 slots.
  [#100](https://github.com/dsx-ai-factory/vmctl-library/pull/100)

### Fixed

- Decode 1–12-byte inline transmit data segments without treating the inline flag as
  length, preventing valid short tails from dropping frames and stopping the SQ.
  [#101](https://github.com/dsx-ai-factory/vmctl-library/pull/101)
- Drop Ethernet frames exceeding posted receive-buffer capacity after VLAN stripping
  before writing guest memory; consume the receive WQE and report an error completion
  with zero bytes. Receive protection failures caught before DMA also report zero
  bytes. RDMA and InfiniBand receive paths are unchanged.
  [#103](https://github.com/dsx-ai-factory/vmctl-library/pull/103)

### Upgrade and compatibility

- The first successful load migrates persistent device state to version 4, which
  older packages cannot read. Preserve a backup for rollback and explicitly set
  non-default legacy VF counts, SR-IOV and privilege settings before upgrading.
  See [persistent firmware configuration](README.md).
- Kernel HMFS bridge forwarding and FDB edit permissions are supported in the
  specific cases covered by [#100](https://github.com/dsx-ai-factory/vmctl-library/pull/100).
  This does not qualify all kernel HMFS/HWS configurations; the standalone fixture
  defaults to firmware steering (`dmfs`).

### Known limitations

- Support is limited to the configurations and behavior documented in [the device guide](README.md) and the
  standalone guides.
- InfiniBand remains experimental; hardware throughput, latency, and full adapter
  equivalence are outside its acceptance scope.
- Multiport is opt-in and requires peer acknowledgement; checkpointing requires an
  inactive switch without a pending transition. Dynamic sibling wire/SF rules must
  be reprogrammed after reactivation. Cross-revision checkpoint compatibility is not
  guaranteed. See [paired uplinks and multiport](README.md).
- Source CI does not establish live offload performance or full guest qualification.
  The tag annotation records exact-target source qualification evidence.
