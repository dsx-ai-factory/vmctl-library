<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# mlx5 device

The mlx5 device models a network device connecting a compute VM and a DPU VM.
It can expose a second DPU port for a lab with two fabric connections.

## When to use it

Use it to explore how compute and DPU software interact with a shared network
device, including provisioning and forwarding behavior.

## Connections

Bind the compute and DPU VMs to the device's named ports. Connect each DPU uplink
to the managed network representing that part of the fabric. The lab controls
which ports and networks participate.
