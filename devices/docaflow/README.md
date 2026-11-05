<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# DOCA Flow packet actions

`docaflow` provides the shared packet actions that enable DOCA Flow routing
in emulated devices:
MAC address replacement, IPv4 TTL SET/ADD, TCP/UDP port replacement, and checksum
updates. IPv4 address replacement composes with those actions. The existing
[mlx5 device](../mlx5/README.md) uses this library from its pattern executor.

```go
import "github.com/nvidia-dev/vmctl/devices/docaflow"
```

The library accepts packet bytes and logical header fields. A device translates
its command formats into `Action` values and supplies their operands. The device
continues to own rule matching, forwarding destinations, counters, and lifecycle.
The mlx5 implementation, including PRM/HWS decoding, DMA, queues, interrupts,
and steering resources, remains under `devices/mlx5`.

| API | Purpose |
| --- | --- |
| `Apply(frame, actions)` | Apply an ordered action list atomically to a private packet copy |
| `New(frame)` / `Editor.Edit(action)` | Interleave action execution with device-owned metadata operations |
| `Editor.Read(field)` | Read a logical field from the current packet copy |
| `Editor.Bytes()` | Transfer the completed packet to the caller |
| `ChecksumDelta` | Update a checksum for changed words |

MAC fields expose upper/lower segments so devices can preserve partial-field
SET semantics. `Action` specifies the field, operation, bit offset/length, and
value; it contains no device command IDs or guest-memory addresses.

An editor belongs to one packet transaction. Publish its bytes only after all
operations succeed, and discard it on error. `Apply` returns no packet on failure
and leaves the caller's input unchanged. Errors wrap `ErrInvalidPacket` or
`ErrInvalidAction` and include the failed field and expected/actual values.

IPv4 edits support unfragmented packets without options, with zero or one VLAN
tag. Address and port edits support TCP/UDP. Checksum updates preserve the input
checksum residual, including existing errors; a disabled UDP checksum stays
disabled. TTL ADD wraps modulo 256. The caller owns expired-TTL policy.

The library and mlx5 device share [devices/go.mod](../go.mod) so native device
builds stage both sets of source files. Other device implementations can import
`docaflow` without importing the mlx5 device.

From the repository root:

```sh
go -C devices test ./docaflow/...
go -C devices test ./mlx5/...
```

The external-package tests exercise MAC/address/port rewrites, TTL changes, checksum
preservation, atomic rejection, and diagnostics through the public library API.
The mlx5 captured-command regression and existing mlx5-doca integration workflow
verify the same actions through real DOCA Flow programming. The library does not
require another example, device implementation, or runtime process.
