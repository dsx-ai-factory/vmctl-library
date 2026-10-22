<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Native MFT compatibility

Official MFT tools access the native PF through its PCI vendor capability and
ICMD register mailbox. The primary DPU authority authenticates peer membership
and executes MFT and custom control requests against the same durable firmware
state. Local DPU requests use in-process queues. Callbacks are bounded and do
not perform storage I/O. An unavailable authority produces a timeout.

The implemented subset includes privilege queries, NVConfig for
`INTERNAL_CPU_MODEL`, `NUM_OF_VFS`, and `SRIOV_EN`, reset, board identity, and
read-only firmware inventory. Shared boot parameters own privilege and VF
capacity; conflicting guest writes are denied. Responses are retained under
backpressure without applying a persistent write twice.

`flint -d <PCI-address> q full` uses MCAM, MCQS, MCQI, MQIS, and MGIR. Firmware
identifies itself as `VMCTL_SOFTWARE`; it does not claim a released NVIDIA
firmware image. Factory MAC and serial come from persistent device identity,
independently of live Linux interface MAC overrides. Flash burning and image
reads are unsupported. Unsupported registers and restrictions fail explicitly.

The library DPU image's [native MST test](../../../library/dpu/tests/native-mst/test.sh)
checks native management discovery and configuration queries on both DPU
physical functions. Standalone helpers `mft-install.sh`, `mft-guest.sh`,
`mft-actions.sh`, and `flint-guest.py` support manual probes in simulated guests.
The installer checks the pinned external MFT package and its architecture.

With the pinned Core submodule initialized, run protocol and authority tests
from the Library repository root:

```sh
go -C devices/mlx5 test ./management ./firmware ./control
```

These tests cover privilege enforcement, malformed requests, reply spoofing,
timeouts, durable configuration, register buffer sizing, and backpressure.
They do not substitute for live vendor-tool qualification inside a guest.
