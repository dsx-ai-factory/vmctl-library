<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Stock-driver host PF / ECPF fixture

Run on an ARM64 KVM host with AAVMF and the installed `vm` client:

```sh
bash devices/connectx9/tests/ecpf/run.sh /absolute/path/to/evidence
```

The wrapper stages the current device sources, boots three VMs, installs stock
Ubuntu verbs/perftest and kernel modules, queries the ECPF inventory through
stock DEVX, tests ECPF driver unbind/rebind, then
verifies 384 RDMA WRITEs with eight outstanding operations. It removes its stack
on exit. The `cx9-ecpf-*` VM names must be unused. It requires package-network
access and `/usr/share/AAVMF/AAVMF_CODE.fd`.

One device instance supplies `ecpf` to the controller and `host` to the GPU-host
surrogate, with `management: ecpf`. Only the ECPF has an Ethernet network in the managed profile. Host Ethernet
and RoCE frames cross the authenticated native peer link to that uplink. Another standalone CX9 is the transfer peer. Host and ECPF own
separate DMA address spaces and command/resource state. No BF3 model is imported.

The driver-control test uses ordinary sysfs mlx5 driver unbind/rebind. The host
receives 5/5 replies, then 0/3 while the ECPF is unbound, then 5/5 after rebind.
The test restores the driver binding on failure. It does not issue a private
control command or replace the stock driver.

`inventory-test.sh` compiles a read-only C test client against stock libmlx5
and libibverbs. It checks ECPF PF-enable policy and zero VF capacity, and checks
that the host role is denied. Run `inventory-setup.sh` in the control guest first
when exercising this stage manually. Unit tests cover disabled/reset inventory;
unbinding mlx5_core removes the DEVX device, so it cannot be queried then.

`vport-test.sh` compares the host's local vport context/state and UC/MC/VLAN lists
with the ECPF's remote view using a read-only DEVX probe. It changes the host MTU,
adds/removes a multicast address through stock `ip`, checks
host-side remote access denial, then stops/restarts the host and verifies
withdrawal and republication. It restores the 4096-byte netdev MTU and recopies
its tools after reboot because Ubuntu may clear `/tmp`.
It also compares all returned current/maximum GENERAL and GENERAL_2 HCA capability bytes
between the host and ECPF, before and after host restart, and checks remote
capability access denial/withdrawal for both groups. It also compares manager
self NIC context/state/lists with the explicit manager-vport query. It checks the ECPF's eswitch administrative-state query. Policy writes
remain model-tested until stock eswitch setup is enabled. The probe reads ESW
contexts for manager self, explicit manager, host and uplink, verifies their
unsupported features remain zero, and rejects nonexistent VFs and host-role
access. ESW_FUNCTIONS_CHANGED delivery remains model-tested because the stock
eswitch profile is not yet advertised.

A separate `disconnect-test.sh` stops and restarts the controller VM and
checks grant revocation/recovery while the host remains running.

The RDMA verifier is reused from `../rdma/verify-transfer.py`. Source and
receiver buffers start differently; actual destination bytes must match the
source. The buffer is `/dev/shm/mock-gpu.bin`, **host RAM on tmpfs**, not GPU
memory. On the tested Ubuntu 24.04 kernel, writable long-term registration of
an ext4-backed `/tmp` mapping fails with EFAULT. Interface names are discovered
for verbs rather than assuming `mlx5_0`.

The ECPF-owned-uplink follow-up ran the fresh-create/setup/test/automatic-cleanup
wrapper end-to-end on spark4, using temporary `cx9-owned-*` names. A separate
`topology-test.py cx9-owned` check confirmed the host had no direct native
Ethernet uplink; the canonical wrapper now includes this check. See the
[follow-up report](../../../../docs/connectx9-managed-uplink-report.md) for the
package digest, evidence and scope.

This tests host-enable ownership and the ECPF-owned legacy packet path. ECPF eswitch management, representors,
plane groups, Xplane, and BF4 platform qualification remain unimplemented.

On failure, `run.sh` records each guest’s addresses, routes, neighbors and dmesg
before cleanup, with a timeout on each diagnostic read. The original failure
exit status is retained.

The read-only probe checks manager ESW state through self and explicit selectors
and local uplink state before/after host restart, and denies these selectors
from the host role. Administrative writes and forwarding isolation are covered
by model tests until stock management capability advertising is enabled.
