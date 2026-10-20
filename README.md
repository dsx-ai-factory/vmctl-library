<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# vmctl-library

## Source dependency workflow

Use a recursive clone and `./source-workspace -- COMMAND ...` for source builds.
See [pinned source dependencies](docs/source-dependencies.md) for setup,
commands, prerequisites, and the validation boundary. Published artifacts are
not required for this interim source workflow.

Reusable images, device implementations, and boot firmware for vmctl.

This repository is being established alongside [vmctl](https://github.com/NVIDIA-dev/vmctl). It contains an initial source copy, including recipes, tests, device code, and firmware sources. Source builds use the pinned core submodule through the source workspace. Live image and device qualification remains subject to the migration gates.

## Ownership

| Component | Intended location |
| --- | --- |
| NICo dependency, payload, and control-plane images | `library/nico/` |
| Native DPU OS, vendor tools, and provisioning runtime | `library/dpu/` |
| Generic BMC images, mock, and power shim | `library/bmc/` |
| mlx5 device, guest backend, and device-specific firmware | `devices/mlx5/` |
| Power/reset controller device | `devices/power_reset_controller/` |

Core retains the device SDK and runtime, generic image/device/firmware transport and build machinery, base operating systems, DHCP/NAT/PXE and generic ToR/FRR bootstrap images, and vmctl development infrastructure. Complete NICo and DPF labs belong in [vmctl-examples](https://github.com/NVIDIA-dev/vmctl-examples).

Existing directory names are retained initially to reduce unrelated path churn. NICo lab layers require a file-level ownership review before import: reusable payloads belong here; site-specific configuration belongs with examples.

## Consumption contract

Consumers use installed `vm` tooling and pinned source submodules during this phase. The source workspace supplies the core module and build tooling without a sibling checkout. Immutable published artifacts remain the eventual consumption model.

The default OCI namespace is `nvcr.io/0494871591892252/devtech-core`. Preserve existing logical image names and OCI repository names during extraction. Repository creation does not authorize artifact publication or changing ownership of existing mutable tags.

See [the migration plan](docs/migration.md) and [the source-copy review](docs/initial-pr.md).

## Source-copy status

See [the import manifest](docs/import-manifest.json) for file hashes and executable flags. The initial source copy came from the local working tree; subsequent native DPU consolidation is documented in [the DPU README](library/dpu/README.md). The manifest does not assert that the snapshot matches a committed core revision. Generated VM images, caches, and ignored build inputs are excluded. Binary device test fixtures are retained. No build, boot, publication, or migration-completion claim is made by this import.
