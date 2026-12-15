<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Device topology

One logical device exposes a host PF and a primary DPU physical function, plus
an optional second DPU physical function. Each function has independent PCI
registers, queues, and DMA state. The primary DPU owns shared firmware authority.

```yaml
version: "0.5"
devices:
  nic:
    build: ./cmd/mlx5-direct
vms:
  host:
    devices:
      nic:
        source: nic
        port: host
  dpu:
    devices:
      nic:
        source: nic
        port: dpu
      nic-b:
        source: nic
        port: dpu-b
```

Omit `nic-b` for a single physical port. Each DPU port can bind a managed network;
omitting that binding leaves its uplink disconnected. See the complete
[single-port](standalone/direct.yaml) and [dual-port](standalone/direct-dual.yaml)
fixtures for network bindings.

## State and forwarding

The primary DPU firmware worker owns durable configuration in `VMD.FS()`.
Local DPU management uses in-process queues. Host and secondary-DPU requests
use authenticated peers. All physical functions share board identity, privilege mode,
and configured VF capacity. DPU PFs share a discovery GUID but start with separate forwarding tables.
In negotiated multiport mode the primary can own the FDB root for both uplinks.
The sibling transport carries copied packets and steering metadata. Each PF
continues to own its PCI queues and DMA.

The host supports up to 32 VFs. DPU functions expose native host representors
and up to 63 Ethernet SFs. Host PF/VF traffic terminates on `dpu`. Traffic for
the second wire requires either a negotiated peer destination or guest switching.
The [bridge fixture](standalone/bridge.yaml) also checks untagged
native Linux-bridge forwarding with both DPU PFs in switchdev mode. The bridge fixture does not exercise hardware steering VLAN edits.

```mermaid
flowchart LR
    H[Host PF and VFs] <-->|PCI DMA and MSI-X| N[Host mlx5 model]
    N <-->|Authenticated frames| D[Primary DPU model]
    D <-->|PCI DMA and MSI-X| R[Native representors and uplink]
    R <--> O[DPU software OVS]
    D <-->|Native network capability| P[Managed network]
    N <-->|Management requests| A[Primary DPU authority]
    D <-->|Local management queues| A
    B[Second DPU function] <-->|Management requests| A
    A <--> F[Device-owned firmware state]
```

Function reset preserves durable configuration. Stack teardown deletes the
logical device and its state. See [firmware control](CONTROL.md) for lifecycle
and request semantics.
