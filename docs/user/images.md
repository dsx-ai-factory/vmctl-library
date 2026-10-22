<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# VM images

Start with an image that provides the role your VM needs, then add a child
image for your own software or configuration. Use these building blocks to
assemble a topology; the [examples](https://github.com/NVIDIA-dev/vmctl-examples)
show how they work together.

## Choose an image

| Image family | When to use it |
| --- | --- |
| [Ubuntu bases](https://github.com/NVIDIA-dev/vmctl/tree/main/library/roots) | Start a general-purpose Linux machine or build your own appliance. Recipes cover Ubuntu 26.04 on amd64 and arm64, and Ubuntu 24.04 on arm64. |
| [Network appliances](https://github.com/NVIDIA-dev/vmctl/tree/main/library/network) | Give a lab address assignment, outbound routing, network boot, or a top-of-rack switch. |
| [BMC images](bmc.md) | Give a machine a separate management controller with a Redfish interface. |
| [DPU operating system](dpu.md) | Run the operating system and shared services of a virtual DPU. |
| [NICo images](nico.md) | Assemble an infrastructure control plane and its provisioning services. |
| [vmctl development image](https://github.com/NVIDIA-dev/vmctl/tree/main/library/agents/vmctl) | Work on vmctl inside a dedicated development VM. |

The base, network, and development recipes live in vmctl. The [library](https://github.com/NVIDIA-dev/vmctl-library) owns
the BMC, DPU, and NICo components. They can be used together in the same stack.

## From image to topology

![A library image can be used directly or extended into a child image; VM instances are then connected in a stack.](diagrams/image-workflow.svg)

An image is reusable software. A stack describes how its VM instances fit into
your lab.

## Build and reuse

The catalog describes checked-in recipes; it is not a list of images already
installed on your machine or published to a registry. Follow the
[source checkout guide](../source-dependencies.md) and the selected component's
build instructions. Build or acquire parent images before their children.

Use a child image for reusable changes. Stack configuration supplies the
connections and settings that belong to a particular deployment.
