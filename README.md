<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

> **Alpha release — APIs may change.**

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
| [BF4 / ConnectX-9 Weave devices (draft)](docs/weave-devices.md) | Independent device models and shared mechanisms from the two-node Weave qualification; compatible Core APIs required |
| [mlx5 device](docs/user/mlx5.md) | Virtual network device, guest backend, and device-specific firmware |
| [DOCA Flow packet actions](devices/mlx5/docaflow/README.md) | Shared MAC/IP/port rewrites, TTL changes, and checksum handling used by device models |
| [InfiniBand device](docs/user/infiniband.md) | Experimental pair of mlx5-compatible HCAs, virtual IB cable, and stock-driver acceptance workflow |
| [RShim device](devices/rshim/README.md) | BlueField RShim PCI model, console, networking, and boot transport |
| [BlueField FRU device](devices/bluefield-fru/README.md) | Read-only EEPROM and IPMB inventory for stock BlueField-3 BMC firmware |
| [BlueField MCTP device](devices/bluefield-mctp/README.md) | Experimental MCTP/NC-SI responder for stock BlueField-3 BMC firmware |
| [Power/reset controller](docs/user/power-reset.md) | Power and reset control for virtual devices |
| [NICo images](docs/user/nico.md) | Dependencies, payloads, and control-plane images |
| [BMC images](docs/user/bmc.md) | BMC appliances, mock services, and power shims |
| [NVLink switch tray](library/nvswitch/README.md) | Simulated NVOS: NVUE, NMX-C partitions, NVOS SSH, and a partition-enforcing NVLink data path |

Device versioning, build instructions and compatibility limits are described in
[device source releases](docs/device-releases.md). Browse the
[per-device changelogs](docs/device-releases.md#device-changelogs) for release history.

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

## Continuous integration

See [CI setup](docs/ci.md) for the host-safe checks and public source dependencies.

## Licensing and contributions

First-party source is licensed under [MIT](LICENSE). This project is currently
not accepting contributions; see [CONTRIBUTING.md](CONTRIBUTING.md).

Source dependencies are separate projects and retain their own licenses:

| Source dependency | Repository | License at the recorded pin |
| --- | --- | --- |
| `deps/vmctl` | [source](https://github.com/NVIDIA/vmctl) | [MIT](deps/vmctl/LICENSE) |

External sources are fetched by the build recipes. See
[source dependency scope](THIRD_PARTY_NOTICES.md) for their licenses and use.
