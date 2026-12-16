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
before applying the lab additions. The discovery image omits physical GPU
packages and services. It retains Scout, NIC inventory, kernel-module and
shared-library checks, and the lab's DHCP network for the hosts' MAC addresses.

## HBN control-plane traffic

The lab image sets the NVUE `ip2me` policer to 10,000 packets per second for
traffic addressed to the DPU. Set the Packer variable `nico_hbn_ip2me_pps`
to an integer from 10 to 50,000 at image build time. Use 1,000 for the stock
HBN 3.4.0 rate. The burst and other policers keep their vendor settings.

The DPUFlavor installs a supervisor job that runs after HBN applies its startup
configuration. It skips applying changes if NVUE has an active pending revision.
Check the operational rate inside HBN with
`nv show system control-plane policer ip2me`. Use tenant hosts as endpoints
when measuring forwarded traffic.

## Try a complete topology

Start with the [NICo local lab](https://github.com/NVIDIA-dev/vmctl-examples/tree/main/examples/nico-local)
to see the controller alongside compute nodes, DPUs, management controllers,
and switches. Adapt that topology to the behavior you want to investigate.
