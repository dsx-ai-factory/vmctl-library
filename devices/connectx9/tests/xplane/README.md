<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Stock Xplane two-plane fixture

This fixture uses one managed native CX9 instance with `planes: "2"`, two
controller ECPFs, two host PFs and two independent peer NICs. Xplane controls
DOCA OVS's **system/software datapath**. It does not qualify hardware PLB,
DPA execution, an existing RC connection changing planes, or real BF4 firmware.
The peer NICs have independent QPs and live in separate network namespaces.

## Setup on an ARM64 KVM host

Use the installed `vm` CLI. Stage with `python3 scripts/stage-connectx9.py`,
then `vm stack up -f devices/connectx9/tests/xplane/vm.yaml`.
The fixed VM names start with `cx9-planeprobe`; do not run two copies together.

1. On the controller, install `linux-modules-extra-$(uname -r)`, load
   `mlx5_core`, and run `devlink dev eswitch set pci/0000:01:00.0 mode switchdev`
   and the equivalent command for `0000:02:00.0` before configuring OVS.
2. Copy and run `install-ovs.sh` as root on the controller. It installs public
   signed DOCA OVS packages pinned to `3.5.0052-1`.
3. Supply unmodified ARM64 `/usr/bin/xplane` and `/usr/bin/doca-xplane-client`
   from `nvcr.io/nvidia/doca/xplane@sha256:b7c51feae64b3a2d8c25dd3c49e9474da07062da614794914eeb7a6cb05aa781`.
   Copy them to `/tmp/xplane` and `/tmp/doca-xplane-client` on the controller.
   Run `controller.sh` as root. Start Xplane after OVS; if OVS is restarted,
   restart `cx9-xplane.service` as well.
4. Run `../ecpf/guest-setup.sh` as root on the host with
   `CX9_TEST_IP=198.18.50.1`. On the peer, install `perftest rdma-core
   ibverbs-utils linux-modules-extra-$(uname -r)`, load `mlx5_ib`, and run
   `peer.sh` as root. Preserve each NIC's configured MAC address.
5. Copy `../ecpf/buffers.sh` to `/tmp/cx9-buffers.sh` on host and peer;
   copy `capture-icmp.py` to `/tmp/capture-icmp.py` on the peer.

On the machine running `vm`, run these **sequentially**:

```sh
bash devices/connectx9/tests/xplane/rdma-planes.sh /absolute/evidence/rdma
bash devices/connectx9/tests/xplane/maintenance-test.sh /absolute/evidence/maintenance
```

The RDMA matrix performs 64 WRITEs for each of three sizes (256, 4097,
65536 bytes), both directions, on each selected plane: 768 total WRITEs and
12 destination-buffer comparisons. Perftest maps an 8 MiB host-RAM file;
this is the agreed mock-GPU memory shortcut, not GPU memory registration.
Maintenance checks verify each single-plane path with packet captures, both
planes disabled, and recovery. It restores both maintenance settings to false
on successful completion. Failure leaves evidence and the lab for diagnosis;
restore maintenance manually before reuse. Never run the two scripts together.

Teardown only this fixture with `vm stack down -f
 devices/connectx9/tests/xplane/vm.yaml` after preserving evidence.
See [the report](../../../../docs/connectx9-xplane-two-plane-report.md).
