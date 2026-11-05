<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Component library

Reusable images, virtual devices, and boot firmware for vmctl. Use these
components as building blocks for your own stacks or with the
[examples](https://github.com/NVIDIA-dev/vmctl-examples).

## Browse components

Start with the [VM image catalog](docs/user/images.md) to choose a base image,
network appliance, or product component for your topology.

| Component | What it provides |
| --- | --- |
| [DPU operating system](docs/user/dpu.md) | Ubuntu ARM64, native mlx5 drivers, DOCA OVS, and shared provisioning services |
| [mlx5 device](docs/user/mlx5.md) | Virtual network device, guest backend, and device-specific firmware |
| [InfiniBand device](docs/user/infiniband.md) | Experimental pair of mlx5-compatible HCAs, virtual IB cable, and stock-driver acceptance workflow |
| [RShim device](devices/rshim/README.md) | BlueField RShim PCI model, console, networking, and boot transport |
| [Power/reset controller](docs/user/power-reset.md) | Power and reset control for virtual devices |
| [NICo images](docs/user/nico.md) | Dependencies, payloads, and control-plane images |
| [BMC images](docs/user/bmc.md) | BMC appliances, mock services, and power shims |
| [NVLink switch tray](library/nvswitch/README.md) | Simulated NVOS: NVUE, NMX-C partitions, NVOS SSH, and a partition-enforcing NVLink data path |

## Build a component

Start by [getting the sources](docs/source-dependencies.md), including the
pinned vmctl dependency. Each component's instructions describe its build
requirements and validation scope.

Use the installed `vm` command. Follow each component's build instructions
and verification steps. Build parent
images before their children; a child build does not rebuild its parent.

vmctl provides the device SDK, image and artifact tooling, base operating
systems, and generic network appliances. The [library](https://github.com/NVIDIA-dev/vmctl-library) supplies the product
components that use those facilities.

## Use components in a lab

Complete NICo, DPF, and BMC workflows are in
[examples](https://github.com/NVIDIA-dev/vmctl-examples). Read the relevant
component and lab guide for supported configurations and runtime limitations.

The default OCI namespace for publishing artifacts is
`nvcr.io/0494871591892252/devtech-core`. Build or acquire the parent images
required by the selected recipe.

## Licensing and contributions

First-party source is licensed under [MIT](LICENSE). This project is currently
not accepting contributions; see [CONTRIBUTING.md](CONTRIBUTING.md).

Source dependencies are separate projects and retain their own licenses:

| Source dependency | Repository | License at the recorded pin |
| --- | --- | --- |
| `deps/vmctl` | [source](https://github.com/NVIDIA/vmctl) | [MIT](deps/vmctl/LICENSE) |

The embedded Mokka GB200 fixture retains [Apache-2.0](third_party/k8s-test-infra/LICENSE).
See [third-party notices](THIRD_PARTY_NOTICES.md) for its source and attribution.

## External materials

NOTICE AND DISCLAIMER: This software automatically retrieves, accesses or interacts with external materials. Those retrieved materials are not distributed with this software and are governed solely by separate terms, conditions and licenses. You are solely responsible for finding, reviewing and complying with all applicable terms, conditions, and licenses, and for verifying the security, integrity and suitability of any retrieved materials for your specific use case. This software is provided "AS IS", without warranty of any kind. The author makes no representations or warranties regarding any retrieved materials, and assumes no liability for any losses, damages, liabilities or legal consequences from your use or inability to use this software or any retrieved materials. Use this software and the retrieved materials at your own risk.
