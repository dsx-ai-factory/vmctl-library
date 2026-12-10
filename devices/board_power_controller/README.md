<!-- SPDX-License-Identifier: MIT -->
<!-- Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved. -->

# Board power controller

Bind one instance per board. To control one to eight arbitrary VMs, set
`parameters.host_count` on the device instance (for example, `host_count: "4"`).
Attach the controlling BMC to `management` and each target VM to a consecutive
port from `host1` through the configured count. A full cycle powers off in
descending order and powers on in ascending order. Each power-on waits for
vmctl to acknowledge the previous VM start. Guest services may still be booting.

Omitting `host_count` selects the original NICo wiring. Bind the host BMC to `management`, the compute
host to `compute`, the DPU to `dpu`, and its BMC to `dpu_bmc`. Only the host
BMC gets a PCI function (1234:11f2). The other three attachments are daemon
power handles and have no guest-visible registers.

On a host Redfish `FullPowerCycle`, the virsh shim writes a 32-bit little-endian
1 to offset zero in BAR0. The device powers off the compute host, DPU and DPU
BMC through vmctl. Once the readback is 1, the shim writes 2 to restore power.
The DPU BMC starts first, then the DPU, then the compute host. A successful
readback of 2 acknowledges VM power-on; guest readiness is separate.
Readback 0 means unknown, 3 means busy, and 4 means failure. The device
logs which target failed. A failed off phase prevents the shim from restoring
power. The host BMC remains available throughout the operation.

The NICo example renderer selects these bindings with
`NICO_LOCAL_BOARD_POWER=true`. Build the example against the matching library
and rebuild the host BMC image to include the adapter and shim. Generic guest
reboots and Redfish `ForceRestart` continue through the host's normal power
target. This board configuration replaces the two-port controller's automatic
DPU start on a compute-host reset.
