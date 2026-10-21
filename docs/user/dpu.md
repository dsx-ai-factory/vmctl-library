<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# DPU operating system

The DPU image supplies the operating system and shared services for virtual
DPUs used in NICo and DPF labs. Use it when a lab needs a DPU that can be
provisioned and managed alongside a compute node.

## What comes installed

The Ubuntu 24.04 ARM64 image includes the mlx5 driver and MFT tools, DOCA Open
vSwitch, Kubernetes tooling, and containerd. Forge Scout and LLDP support
discovery; vmctl helpers handle first-boot integration, firmware media, status,
and network initialization.

![Installed DPU software: NVIDIA drivers and tools, DOCA OVS, Kubernetes and containerd, Scout and LLDP, and vmctl bootstrap and network helpers above Ubuntu ARM64.](diagrams/dpu-installed.svg)

These are the ingredients for a managed DPU, not a pre-enrolled cluster. A child
image and deployment supply the DPU's identity, control-plane endpoints, and
first-boot configuration. DPF controls when kubelet starts and which workloads
run on the node.

## Example: deploy HBN for tenant networking

The NICo local lab deploys Host-Based Networking (HBN) onto the prepared DPU.
HBN is an additional workload, not part of the shared image's preinstalled
software. Kubernetes and containerd run its containers on the DPU.

![NICo configures HBN; DPF deploys services. HBN uses NVUE and FRR to configure Linux networking, while DPF service chaining programs DOCA OVS.](diagrams/dpu-hbn.svg)

NICo's DPU agent applies tenant networking through HBN. NVUE applies network
configuration, and FRR handles routing protocols and route installation. Linux
interfaces, VRFs, and VXLAN provide the routing behavior inside the DPU VM.

DPF's service-chain controllers connect the service interfaces through DOCA
OVS. HBN owns tenant routing; DPF owns service chaining. This lets a lab explore
how control-plane choices change connectivity between compute nodes and the
fabric.

See the [NICo local lab](https://github.com/NVIDIA-dev/vmctl-examples/tree/main/examples/nico-local)
for the deployment and its tested scope. The
[DPU component instructions](../../library/dpu/README.md) cover building the
shared image and verifying its installed services.
