<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Import reusable components and consolidate the native DPU runtime

Copy NICo, BMC, DPU, mlx5, power/reset, and device firmware assets into vmctl-library while keeping core unchanged. Generic ToR/FRR remains in core alongside DHCP/NAT/PXE.

The library DPU now owns the native runtime previously duplicated in the NICo-local and DPF children: vendor driver/MFT, DOCA OVS, Kubernetes/containerd prerequisites, switchdev/network initialization, Scout, firmware services, and shared first boot. Remove the NVUE/Flint shims, software backend and saved OVS, packet-DMA module, Podman, and dependent legacy launcher units. The image installs native vendor tools directly instead of relying on a child to delete and replace them.

Successful runtime installation writes the `native-v1` contract marker. The companion vmctl-examples PR #1 requires it and retains only site defaults, the first-boot hook, and debug policy in each DPU child. Rebuild the parent before children; old software parents are rejected. Runtime names remain compatible with the existing DPF flavors. NICo-local's RDMA namespace and IPv6 firmware-status support become the shared behavior.

Validation includes fixture-based installation and failure propagation, native helper selection/source staging, switchdev/OVS behavior, deployment bootstrap, runtime configuration tests, HCL parsing, and Python/shell syntax checks. New packaging/consumer regressions fail against the previous recipes. Runtime tests moved with their implementation. See `docs/import-validation.md` for results and `library/dpu/README.md` for the deployment contract.

This remains a migration PR, not a release qualification. Core staging/Go dependencies and other cross-repository workflows are unresolved. No image build, VM boot, live deployment, or artifact publication has been performed. Original import hashes remain provenance records; later changes are marked in the manifest.
