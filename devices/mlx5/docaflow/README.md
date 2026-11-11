<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# DOCA Flow packet actions

`docaflow` provides the shared packet actions that enable DOCA Flow routing
in emulated devices:
MAC address replacement, outer VLAN TCI replacement, IPv4 DSCP SET, IPv4 TTL SET/ADD, TCP/UDP port replacement, and checksum
updates. IPv4 address replacement composes with those actions. The existing
[mlx5 device](../README.md) uses this library from its pattern executor.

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
| `Begin(frame)` | Stage header edits without copying the payload; keep input immutable until publication |
| `Editor.Read(field)` | Read a logical field from the current packet copy |
| `Editor.Bytes()` | Transfer the completed packet to the caller |
| `Editor.CommitOwned()` | Commit successful staged edits into exclusively owned input storage |
| `ChecksumDelta` | Update a checksum for changed words |

MAC fields expose upper/lower segments so devices can preserve partial-field
SET semantics. `Action` specifies the field, operation, bit offset/length, and
value; it contains no device command IDs or guest-memory addresses.

An editor belongs to one packet transaction. Publish its bytes only after all
operations succeed, and discard it on error. `Apply` returns no packet on failure
and leaves the caller's input unchanged. Errors wrap `ErrInvalidPacket` or
`ErrInvalidAction` and include the failed field and expected/actual values.

`New` snapshots the complete input immediately. `Begin` borrows immutable input
and stages edits in bounded header storage. After every operation succeeds,
use `Bytes` to obtain an independent result, or `CommitOwned` only when the
caller has exclusive ownership of the original frame. Discard a failed
transaction without committing it. Never reuse an editor after publishing.
Header layout is validated once per transaction; supported writes cannot change
the lengths, fragmentation, protocol or offsets used by that validation.

`OuterVLANTCI` exposes the outer tag's complete 16-bit control information
(PCP, DEI and VID), with partial SET support. It requires a complete 802.1Q or
802.1ad header and works independently of the encapsulated protocol. It preserves
the tag protocol identifier, inner tags, payload and checksums.

IPv4 edits support unfragmented packets without options, with zero or one VLAN
tag. Address and port edits support TCP/UDP. Checksum updates preserve the input
checksum residual, including existing errors; a disabled UDP checksum stays
disabled. TTL ADD wraps modulo 256. The caller owns expired-TTL policy.

`IPv4DSCP` exposes the six DSCP bits and supports bounded SET, including
partial bit ranges. It preserves the two ECN bits and transport bytes, and
updates only the IPv4 header checksum. It does not require TCP/UDP. ECN remains
read-only.

The library has its own [Go module](go.mod). The mlx5 device declares it as a
dependency and uses a local replacement for this checkout. Other device
implementations can depend on `docaflow` without importing the mlx5 device.

The nested location is a temporary native-builder constraint. `vm devices build`
stages and hashes the selected device module directory, including this nested
library, but does not stage local replacements outside that directory. Moving
`docaflow` to a sibling directory, or using an external local replacement from
another device, requires dependency-staging support in the builder. The library
keeps its own module identity and has no imports of the mlx5 implementation.

From the repository root:

```sh
go -C devices/mlx5/docaflow test ./...
go -C devices/mlx5 test ./...
```

The external-package tests exercise MAC/address/port rewrites, TTL changes, checksum
preservation, atomic rejection, and diagnostics through the public library API.
The mlx5 captured-command regressions verify command decoding and execution.
The DPF example in vmctl-examples validates these actions through vendor DOCA
OVS, with routed packet checks and advancing shared-executor counters. The library does not
require another example, device implementation, or runtime process.
