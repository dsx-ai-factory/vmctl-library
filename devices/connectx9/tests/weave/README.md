<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Stock Weave/Xplane functional probe

This disposable BF4/CX9 fixture runs the public Weave `v26.8.0` and Xplane
`3.5.0041` containers directly, with the OVS topology from the pinned upstream
WeavePhysical flavor. It checks a single host/DPU pair before deploying a
separate two-node DPF fleet. It does not execute the upstream 28-spec suite,
inter-node isolation or its unchanged 300 Gbit/s RDMA requirement.

The DPU owns two dual-plane CX9 instances and one dual-plane BF4. The host
attaches their authenticated host PFs. CX9 managers occupy `0000:01:00.0/.1`
and `0000:02:00.0/.1`; BF4 occupies `0000:03:00.0/.1`. The domain-0 mapping is
the previously approved temporary harness adaptation, not native multi-segment
PCI support. Wire MTU 9700 carries tunnel overhead above the upstream 9216 port
MTU. Underlay addresses `10.49.0.2` and `10.57.0.2` encode distinct software
planes; Weave derives the host overlay addresses and routes.

Run from an ARM64 KVM host with the installed `vm` client. Both VM names and
all `weave-native-*` networks must be unused before starting. Stage current
sources, then start the fixture:

```sh
python3 scripts/stage-connectx9.py
python3 scripts/stage-bf4.py
vm stack up -f devices/connectx9/tests/weave/vm.yaml
```

Install `podman`, `linux-image-7.0.0-42-generic` and
`linux-modules-7.0.0-42-generic` in both guests using `apt-get` with
`--no-install-recommends`. Restart each VM and wait until `vm shell` reports
kernel `7.0.0-42-generic`. Install DOCA OVS in the DPU using
`devices/bf4/tests/native/install-ovs.sh`. The host needs no OVS service.
Pull both images in the DPU:

```sh
vm shell weave-native-services-dpu -- sudo podman pull nvcr.io/nvidia/doca/weave-system:v26.8.0
vm shell weave-native-services-dpu -- sudo podman pull nvcr.io/nvidia/doca/xplane:3.5.0041
```

After reboot, copy `tests/sf/create.py` from this device into the DPU as
`/tmp/create.py`, and copy this directory's `setup-services.sh`, `api-smoke.py`
and `create-host-attachments.py` there. Copy `host-dhcp.py` into the host.
Run each guest script as root, in this order:

1. DPU `setup-services.sh`: switchdev, kernel DMFS, OVS-DOCA, BF4 uplinks,
   two BF4 DHCP SFs, upstream bridges, Xplane groups and both Weave services.
   Weave containers run as UID 0, matching the public chart. A final OVS
   restart rebuilds SF discovery and jumbo miss queues before services start.
   Failure restart mirrors Kubernetes recovery of Xplane after OVS disconnects.
2. DPU `api-smoke.py`: network/PF attachment readiness on both CX9s, precise
   duplicate and in-use deletion errors, followed by object cleanup.
3. DPU `create-host-attachments.py`: create the shared tenant and both PF
   attachments used for traffic.
4. Host `host-dhcp.py`: stock systemd-networkd DHCP in two VRFs, with the
   upstream VRF network units. Require `/31` leases on both PFs.

From the host running `vm`, qualify routes and packet effects:

```sh
python3 devices/connectx9/tests/weave/qualify.py --output /absolute/new-evidence
```

`--ssh-host NAME` optionally runs `vm` through that SSH alias. The qualifier
compares actual leases and DHCP option-121 routes with Weave's attachment
status, requires separate software-plane prefixes, pings both gateways,
withdraws one PF attachment while the other remains reachable, recreates it,
checks 9216-byte DF packets, and checks recovery after restarting OVS, including
restored Xplane failover groups. Evidence includes flow/group dumps,
interface counters and exact ping results. It does not infer hardware offload
from API readiness or successful pings.

Remove this exact fixture after collecting guest service logs and evidence:

```sh
vm stack down --force -f devices/connectx9/tests/weave/vm.yaml
```

Live results and remaining acceptance boundaries are recorded in
[`docs/weave-native-services-report.md`](../../../../docs/weave-native-services-report.md).
