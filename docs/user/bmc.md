<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# BMC images

A BMC image gives a compute or DPU VM a separate management controller. Use it
to explore Redfish-based inventory, power control, and installation workflows.

## Connect a controller to a machine

Declare the controller's `power_target` in the stack to bind it to the machine
it manages. The BMC starts its included Redfish service without needing another
image layer or an application download. A controller without a target binding
is rejected at startup.

## Available images

The recipes provide `library/bmc-amd64` and `library/bmc-arm64`. Deployment
settings describe the machine being modeled; a child image can customize the
controller software.

The [component instructions](../../library/bmc/README.md) cover building and
verification. The [BMC and Redfish lab](https://github.com/NVIDIA-dev/vmctl-examples/tree/main/examples/bmc-redfish)
shows a provisioning topology, including the limits of that example's reset model.
