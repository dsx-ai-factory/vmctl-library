<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# eSwitch / DOCA Flow emulation library

`eswitch` is the shared Go execution engine for the emulated eSwitch. The mlx5
device consumes this library. BF3/BF4/CX8/CX9 device implementations can compose
the same engine without importing or copying the mlx5 device package.

```go
import "github.com/nvidia-dev/vmctl/devices/eswitch"
```

The library owns the existing implementation of:

- The common mlx5 command/mailbox and work-queue interface used by native
  drivers and DOCA, with guest DMA and event/completion handling.
- Firmware flow tables/groups/entries, NIC RX/TX and FDB traversal, HWS
  definers/STE/STC/RTC resources, and queued rule programming.
- Matching, forwarding, drop, metadata, packet rewrites, encapsulation/header
  conversion, flow counters, and meters within the implemented command subset.
- Rule/resource ownership, reference tracking, retirement, reset, and cleanup.
- PF/VF/SF packet paths, uplink/peer delivery, congestion handling, and packet
  ownership. Header editing is an internal helper of this engine.

This is the same implementation that the mlx5 device previously owned; the
library is not a second rule store or a separate software-forwarding path.
The guest runs the real DOCA SDK, which programs the common command interface.

## Device boundary

```mermaid
flowchart LR
    Driver[Guest driver and DOCA SDK] --> Adapter[mlx5 or another device adapter]
    Adapter --> Engine[eswitch.Engine]
    Engine --> Rules[Rules, actions, counters, meters]
    Engine --> DMA[Guest DMA and completion queues]
    Rules --> Ports[Packet links and uplinks]
```

`devices/mlx5/host.go` creates `eswitch.Engine` and connects it to the vmctl
native device SDK. mlx5 retains PCI identity, BAR declarations, persistent
firmware/configuration, VPD, management registers, option ROM selection, and
guest services. The library imports none of that package.

| Adapter responsibility | Shared engine API |
| --- | --- |
| Supply guest memory | `New(device.Memory)` |
| Supply MAC/switch identity and supported function topology before enablement | `SetMAC`, `SetSwitchManager`, `DeclareVFs`, `DeclareSFs` |
| Attach command/register callbacks | `Read`, `Write`, `ReadSF`, `WriteSF` |
| Connect peer/uplink packet I/O | `SetPacketLink`, `SetHostFunctionLink` |
| Bind readiness, privilege, and host-function state | `SetFirmwareReady`, `SetHostPrivilege`, `ConfigureHostFunctions` |
| Connect the frontend event loop and interrupts | `SetNotifier`, `HandleEvents`, `MSIXPendingWord`, `ObserveSFInitSegments` |
| Own reset and detach | `Reset`, `Close` |

The supplied memory and packet interfaces are capabilities, not a concrete
hypervisor dependency. Engine operations run on one frontend event thread;
DMA and firmware callbacks must not block. Packet links follow the ownership
and admission contract documented on `PacketLink`. Separate engines own separate
rules and resources; resource identifiers are local to their owning engine.

Optional shared packages provide authenticated peer packet transport (`packet`),
atomic statistics (`statistics`), bounded command capture (`commandcapture`),
and consistent supported capacity bounds (`limits`). Device-owned management
payloads remain outside the packet demultiplexer.

The common frontend deliberately retains the mlx5 PRM wire format and existing
supported capabilities. Selecting another adapter's PCI identity does not
implement additional generation-specific features or change these limits.
Those features need corresponding engine support and device qualification.

## Module and builds

The engine and mlx5 share [devices/go.mod](../go.mod). A new repository device
can use that module directly without a nested `go.mod`; migrate additional Go
requirements into the shared module when adopting it. Existing other device
modules remain independent until they opt in.

The common module lets `vm devices build` stage and hash the library together
with its consumer. No source copy or out-of-tree replacement is needed. A
separate Go module can use a checkout replacement for ordinary Go builds, but
native device builds cannot stage a replacement outside their selected module.

From the repository root, with the pinned `deps/vmctl` dependency initialized:

```sh
go -C devices test ./...
go -C devices test -race ./eswitch/...
go -C devices vet ./...
vm devices build devices/mlx5/cmd/mlx5-direct
```

`consumer_test.go` exercises the exported command/BAR and packet APIs without
importing mlx5: one consumer programs rules, forwards/drops/counts packets,
removes/recreates rules, and resets while a second checks instance isolation.
The full engine suite also covers
captured DOCA commands, HWS programming, actions, counters/meters, ownership,
backpressure, resource teardown, and DMA. Native mlx5 integration tests verify
that the device runs the shared engine.

## Qualification target

The original acceptance target remains a complete NICo deployment/test suite
passing against the emulated device. Passing controller unit/mock tests alone
does not establish that result. See the [qualification evidence](../mlx5/QUALIFICATION.md)
and [candidate NICo, SimX, DPDK, and DOCA test suites](../../library/mlx5-doca/TEST-TARGETS.md).

The current engine executes the supported eSwitch/DOCA Flow behavior. It does
not execute DPA/FlexIO processor binaries. Extracting the library does not
establish DPA support, additional hardware-generation coverage, or full
hardware-facing NICo/SimX qualification.
