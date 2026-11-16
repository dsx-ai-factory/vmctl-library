<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Shared mlx5 HWS mechanisms

This package supplies hardware-steering mechanisms independently of a device
model or the device SDK:

- HWS object kinds, creation-context shapes and NEW_STC descriptor decoding.
- Regular/jumbo definer tag plans, field selection and hardware-order CRC keys.
- Metadata SET/COPY, HASH_RESULT and register-B operand decoding.
- Source-QPN selection at parser bytes 117–119, taken from authenticated ingress
  `source_sqn` metadata. Compiled extraction and the independent reference agree;
  adjacent requestor/loopback control bits remain unsupported.
- EtherType edits, bounded pattern/ARG execution, the existing NAT64 sequences,
  metadata-to-header copies and IPv4/UDP/VXLAN insertion with entropy prediction.
- VLAN removal through `REMOVE_WORDS` STC 0x08 at DW5: first-VLAN anchor,
  zero offset, two or four 16-bit words (one or two tags). This includes the
  shared double-pop STC allocated by the vendor kernel during HWS startup.
  Other anchors, offsets and sizes remain rejected. Packet execution validates
  every requested tag before editing, preserves borrowed buffers, and honors
  IGNORE/ALWAYS reparse without changing ingress metadata. BF3, BF4 and CX9
  retain rule/resource ownership and delegate these packet edits here.
- Inline VLAN insertion through `HEADER_INSERT` STC 0x0b at DW6:
  packet-start anchor, 12-byte offset and four-byte inline TPID/TCI from
  WQE DW7. This form requires no ARG object and remains distinct from the
  existing ARG-backed tunnel insertion. Runtime VLAN words and frame bounds
  are validated, borrowed input is preserved, and reparse is explicit.
- ARG-backed tunnel insertion accepts a 50-byte Ethernet/IPv4/UDP/VXLAN
  header or a 54-byte header with one outer 802.1Q/802.1ad tag. The STC size
  is carried through argument binding and packet execution; direct callers may
  leave `HeaderInsert.Size` zero to infer either supported shape. Execution
  preserves the tag and inner frame, updates outer lengths/checksums and UDP
  entropy, and rejects truncated arguments, unsupported sizes and frame overflow.
- Miss delivery can wrap an existing GREv0 transparent-Ethernet packet with an
  optional key. Entropy uses the outer IP addresses and protocol 47 with zero
  transport ports; the GRE key and inner packet remain opaque and unchanged.
  Routing, checksum, sequence and nonzero version fields are rejected, as are
  truncated GRE or inner Ethernet headers. This does not enable GRE tunnel
  insertion, decapsulation or matching capabilities by itself.
- IPv6 VXLAN and plain Geneve insertion accept a 70-byte Ethernet/IPv6/UDP/tunnel
  header, spanning two ARG slots. They update IPv6 payload and UDP lengths,
  predicts UDP source-port entropy and computes the mandatory IPv6 UDP checksum.
  The inner packet, DSCP, flow label, tunnel ID and borrowed input remain intact.
  IPv6 extensions, outer VLAN tags, jumbograms and IPv6 Geneve options are unsupported.
- Keyed GREv0 insertion uses an explicit 42-byte Ethernet/IPv4/GRE ARG.
  Execution updates IPv4 length/checksum while preserving the key and inner
  packet. GRE parsing exposes the canonical key and bounded inner Ethernet/IP
  tuple to selectors; reparse clears stale GRE fields. Checksum, routing,
  sequence and nonzero GRE versions remain unsupported. Inner IPv4 TTL and
  IPv6 hop limit are available at parser byte 78 in both cached and reference
  selectors; non-IP inner frames expose zero. Inner TCP/UDP source and
  destination ports occupy bytes 104–107. Cached and reference selectors use
  the inner protocol and family and expose zero for other inner protocols.
- Tunnel decapsulation through `HEADER_REMOVE` STC 0x09 at DW5:
  packet-start to inner-MAC, with decapsulation enabled. Execution removes
  one bounded VXLAN, plain Geneve or GREv0 Ethernet envelope, validates
  lengths, fragmentation, flags and inner Ethernet/VLAN header bounds, and
  preserves the opaque inner payload, including ARP. Other anchor-removal
  forms and unsupported tunnel formats remain rejected. The common Ethernet parser
  separates structural VXLAN validation from RSS's stricter inner-IP checks.

These mechanisms implement bounded wire formats. Captured versus
inferred vendor compatibility notes stay with their implementations. Extraction
does not establish support for every hardware generation or enable capabilities.

## Caller boundaries

The device owns its capability advertisement, command dispatch, resource maps,
allocation limits, owner/protection-domain checks, references, retirement, DMA,
counters, interrupts, forwarding destinations and SF/VF lifecycle. `DecodeSTC`
returns a descriptor and target numbers; the adapter must validate and bind the
actual live objects before publishing a replacement or executing packet work.
Typed descriptor errors retain the firmware rejection category.

`SelectTag` takes a descriptor, a caller-owned `TagCache` and an authenticated
source-vport-to-GVMI resolver. The cache stores immutable extraction plans, not
topology identities. Mapping is resolved during each lookup. Changing the
descriptor invalidates its cached plan. Regular keys hash 32 bytes; jumbo keys
hash the extra 12 bytes followed by the regular key in hardware byte order.
The caller serializes access to each resource's cache.

`Packet` is a borrowed execution view. The caller supplies the device's frame
bound and may supply its packet allocator. Borrowed frame bytes are preserved;
the caller retains and eventually recycles an owned result. Pattern operations
are validated once at programming time using `ValidPatternOp` and
`ValidPatternSequence`. At execution, the caller passes bound operation/ARG
bytes; no shared function resolves a firmware object or accesses guest memory.
Operand snapshots, packet-shape rejection, explicit reparse behavior and ingress
metadata preservation retain the existing BF3 semantics.

BF3 adapts these mechanisms in `model/shared_hws.go`, including conversion of
typed selector failures into its existing structured diagnostics while retaining
the shared cause. CX9 uses the same mechanisms through its own command, queue
and packet adapters, with separate resource maps and plane-local identities.
There is no product-mode flag in this package.

## Verification

```sh
go -C devices/mlx5/shared test -race ./...
go -C devices/bf3 test ./...
go -C devices/connectx9 test -race ./...
```

Standalone tests cover descriptor rejection, cache changes, independent GVMI
resolution, regular/jumbo hash vectors, borrowed-byte isolation, ARG bounds and
encapsulation. BF3 and CX9 queued HWS tests cover object ownership/lifetimes,
packet effects, checksums, counters, retries and allocation bounds through the
adapter. These tests do not claim a new live DOCA Flow qualification.

`SharedRTCDefaultCreate` validates the wire shape of the kernel's reserved-UID
empty RTC default FDB table. It does not grant manager authority or resource
ownership. Device adapters retain role checks, UID0 administration, reference
validation, packet execution and lifecycle state.

ARG storage is bounded to 2,097,152 slots of 64 bytes per model. Both the total
capacity and maximum allocation capability use the shared `ArgumentCountLog`
limit. The shared range index stores one entry per allocation and resolves
interior indices without per-slot map aliases. Allocations have real backing storage and enforce owner and protection
domain isolation. This accommodates a 64 MiB core action pool plus the runtime's
512 reserved slots. Model tests cover allocation exhaustion/reuse, last-slot GTA
writes and packet execution, and completion-failure atomicity. Full Weave traffic
qualification remains pending.

Single-tag keyed GRE insertion accepts an explicit 46-byte ARG alongside the
42-byte untagged form. TPIDs 0x8100 and 0x88a8 are supported with IPv4/GREv0,
an optional DF bit, and exactly the key-present flag and Ethernet payload.
VLAN TCI, GRE key and the complete inner frame are preserved. Length, IPv4
checksum and existing ECN normalization follow the untagged form. Zero-sized
API requests retain the existing UDP-tunnel inference; tagged GRE uses its
explicit size. Other GRE flags, IP options, nested outer tags and fragments
remain rejected.

The native action lifecycle also permits exact 42/46-byte ARG-backed GRE
insertions in DW6 to retire to DW3 DROP. Counters remain attached, the
retired slot stays pinned until rule deletion, and a terminal edit cannot
revive the retired insertion. Other insertion shapes retain their existing
lifecycle rules.
