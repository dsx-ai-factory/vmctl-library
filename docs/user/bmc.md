<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# BMC images

A BMC image gives a compute or DPU VM a separate management controller. Use it
to explore Redfish-based inventory, power control, and installation workflows.

## How BMC Mock runs

The image includes a pinned, patched build of
[`bmc-mock`](https://github.com/dsx-ai-factory/infra-controller/tree/main/crates/bmc-mock)
from NVIDIA Infra Controller. A systemd service starts it in a preloaded Podman
container inside the BMC VM. Startup does not download an application image.
Account state persists in the guest when the container is replaced.

The container shares the **BMC VM's network**. It accepts Redfish HTTPS requests
on TCP **443** by default; `BMC_PORT` changes that port. Clients can inspect the
modeled hardware, manage accounts, request power operations, and configure
supported boot and virtual-media operations.

![BMC Mock runs inside the BMC VM, accepts Redfish HTTPS, and invokes a guest adapter that asks vmctl to operate on the bound target.](diagrams/bmc-runtime.svg)

A factory reset changes only the BMC's own state by default. A deployment that
needs the BMC to ask for DHCP again afterwards, as a restarting BMC does, sets
`BMC_FACTORY_RESET_NETWORK=true`; the
[component instructions](../../library/bmc/README.md#factory-reset-and-the-bmcs-network)
describe what the guest then does.

## How it controls its target

The stack's `power_target` binds the BMC to one compute or DPU VM. BMC Mock calls
the included `vm-bmc-virsh` adapter for target operations. The adapter translates
those requests into vmctl daemon operations; it does not run a separate libvirt
service.

The daemon identifies the calling BMC and resolves its declared target. It
applies supported power changes, boot selections, and configuration-media
operations to that VM. The BMC cannot use this adapter to select another
machine. Startup is rejected if the BMC has no target binding.

## Available images

The recipes provide `library/bmc-amd64` and `library/bmc-arm64`. Deployment
settings describe the modeled machine; a child image can customize the
controller software.

The [component instructions](../../library/bmc/README.md) cover building and
verification. The [BMC and Redfish lab](https://github.com/NVIDIA-dev/vmctl-examples/tree/main/examples/bmc-redfish)
shows a provisioning topology, including the limits of that example's reset model.
