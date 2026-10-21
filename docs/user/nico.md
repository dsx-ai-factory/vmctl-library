<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# NICo images

NICo images provide the infrastructure controller and supporting software for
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

## Try a complete topology

Start with the [NICo local lab](https://github.com/NVIDIA-dev/vmctl-examples/tree/main/examples/nico-local)
to see the controller alongside compute nodes, DPUs, management controllers,
and switches. Adapt that topology to the behavior you want to investigate.
