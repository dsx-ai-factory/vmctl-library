<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# CX9 DOCA HWS probe

Run on an ARM64 KVM vmctl host from the library checkout:

```sh
bash devices/connectx9/tests/hws/run.sh /absolute/path/to/new-evidence
```

The workflow refuses to reuse existing probe VMs or evidence. It stages local
sources, boots a manager ECPF and independent host-PF peer, installs stock DOCA
OVS `3.5.0052-1`, enables DOCA/HWS and checks that the uplink has a positive
OVS port number with no interface error. It then checks packet delivery,
withdrawal, restoration and larger packets. The two VMs are removed on exit;
logs and inspection records remain in the evidence directory.

The jumbo phase restarts OVS after setting `mtu_request=9000`, then restores
the volatile OpenFlow rules. In this DOCA release the shared miss receive
queues retain their original 2 KiB buffers until that restart. The model rejects
oversized receives instead of writing beyond the posted buffer.

This probes the HWS-enabled port's default receive/forwarding pipeline. Its
OpenFlow LOCAL-port rules do not demonstrate that all traffic is offloaded.
It is not the upstream WeavePhysical suite, NICo agent integration, SF lifecycle,
BF4 qualification or a bandwidth acceptance result. See the
[model integration report](../../../../docs/connectx9-hws-report.md).
