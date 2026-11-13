<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# NICo images

NICo images package [NVIDIA Infra Controller](https://github.com/dsx-ai-factory/infra-controller)
and its supporting software for
labs that discover, provision, and allocate machines. Use them when you want
to explore the control plane as part of the topology.

## Choose the role

The image family separates reusable software layers from running services.
Shared layers contain controller prerequisites and application images.
Control-plane images add provisioning services, while lab images add the
artifacts used by a complete experiment. PXE variants support network-boot
provisioning.

Choose the architecture and provisioning path used by your lab. The
[recipes](../../library/nico/) include amd64 and arm64 variants; their names
and parents identify the components to build.

## Reuse the image layers

![NICo prerequisites and application layers extend Ubuntu; DPF and PXE control planes share those layers, and the lab image extends the DPF control plane.](diagrams/nico-layers.svg)

Arrows mean “build a child from this parent,” not network traffic. Both amd64
and arm64 recipes follow these roles.

## Discovery image

The lab image builds the ARM64 Scout discovery image from NICo's own recipe
at the pinned revision. That recipe covers the mkosi configuration and
profiles, the staged helper files, the Scout package and its maintainer
scripts, and the pre-start script. A host boots it and is discovered by NICo
as a physical machine would be.

The lab changes only the postinstall, through the MIT-authored transformation
`boot-artifacts/prepare-scout.py`, which verifies the upstream file checksum
before applying the lab additions. NVIDIA's GPU driver, DCGM, fabric
manager and IMEX need physical GPUs. In their place the image carries the
[simulated GB200 GPU's](../../devices/nvidia_gpu/) guest stack: its stub
`nvidia` driver, Mokka's mock NVML, and NVIDIA's unmodified `nvidia-smi`. A
host with simulated GPUs therefore reports them to NICo, and a host without
them reports none. The image also keeps the lab's DHCP network for the hosts'
MAC addresses.

## Try a complete topology

Start with the [NICo local lab](https://github.com/NVIDIA-dev/vmctl-examples/tree/main/examples/nico-local)
to see the controller alongside compute nodes, DPUs, management controllers,
and switches. Adapt that topology to the behavior you want to investigate.
