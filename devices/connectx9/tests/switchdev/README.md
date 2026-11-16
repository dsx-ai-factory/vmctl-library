<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Stock switchdev representor RDMA fixture

Run `bash devices/connectx9/tests/switchdev/run.sh /absolute/evidence/path` on
an ARM64 KVM host with `vm`, AAVMF and the Ubuntu ARM64 image used by the ECPF
fixture. The `cx9-switchdev-*` VM/network names must be unused. The script
builds a native package, creates three VMs and removes its stack on exit.

The managed device opts in with `eswitch_manager: "true"`. Only its ECPF
advertises eswitch/vport management; the host PF never gains those privileges.
The default profile leaves these flags disabled. This parameter does not
itself install rules or enable a host: stock controller software owns that.

Start the controller and enter switchdev before waiting for the host to boot.
Stock mlx5 grants the host HCA during switchdev setup; waiting for host readiness
first can stall the stack. `controller.yaml` is the controller-only subset of
`vm.yaml` and must retain identical device/network/controller definitions.

Use `CX9_FORWARD_MODE=hardware bash devices/connectx9/tests/switchdev/run.sh
/absolute/evidence/path` (on one shell line) for `tc flower skip_sw` redirects.
The default `software` mode uses `tc matchall skip_hw`. Both modes connect the external host PF representor
and physical uplink. Software mode exercises their queues and FDB slow path with software
forwarding on the controller; hardware mode requires modeled FDB offload.
Hardware mode additionally programs VLAN push/pop rules and verifies traffic
to a stock peer VLAN interface, then restores plain forwarding before RDMA.
The `CX9_FORWARD_MODE=bridge` mode uses a stock Linux bridge
instead of TC redirects. It checks port detachment/restoration and requires
offloaded FDB entries on both ports after the transfers. Untagged bridge transfers and rebind pass; VLAN-aware bridge
forwarding remains unsupported; see the [metadata report](../../../../docs/connectx9-ingress-metadata-report.md).
The `CX9_FORWARD_MODE=ovs` mode installs stock Ubuntu
Open vSwitch, enables TC hardware offload and exercises the same lifecycle.
Its final checks require at least 4 MiB of offloaded IPv4 traffic per direction,
hardware rules on both ports and empty OVS interface errors. The 768-WRITE
lifecycle run passes with OVS 3.3.9; see the
[OVS report](../../../../docs/connectx9-ovs-and-astra-boundary-report.md).
This does not qualify DOCA OVS.
None of these modes qualifies DPA or ASTRA.

The fixture checks host address persistence through networkd restarts, topology,
five pings, 384 RDMA WRITEs with six destination
comparisons, loss of connectivity when the outbound redirect is removed,
restoration, ECPF driver unbind/rebind, switchdev/redirect reconfiguration, and
another 384 WRITEs. It saves stock command output, counters and guest dmesg.
Controller-first boot is intentional; concurrent boot is not qualified.

Buffers use `/dev/shm/mock-gpu.bin`, which is tmpfs host RAM. Real GPU DMA and
the planned RTX Pro devices remain separate work. See the
[profile report](../../../../docs/connectx9-representor-profile-report.md).
