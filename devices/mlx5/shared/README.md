<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Shared mlx5 mechanisms

This independent Go module serves the separate BF3, BF4 and ConnectX-9 models.
It does not depend on the generic device SDK or either model. Legacy mlx5
and the mock GPU do not import it. There is no shared whole-device model
and no product-mode flag.

| Package | Responsibility |
| --- | --- |
| `uctx` | Bounded create/destroy context decoding shared by BF3/BF4/CX9; explicit tools opcode scope, with models retaining UID allocation and permission |
| `protocol` | mlx5 layouts and field codecs |
| `firmware` | Read-only component inventory shared by BF3/BF4/CX9, plus bounded MCC/MCDA transfer state; callers supply identity, management authority and durable worker acknowledgements; explicit no-in-band-reset MFRL inventory is opt-in |
| `privilege` | Shared host/DPU role and mode codec; immutable MFT privilege register adapter for BF4/CX9, with callers retaining capability policy and authority |
| `qos` | Transactional single-port QoS configuration registers: buffer capacity/mapping, pause/PFC masks, ETS traffic classes, PCP/DSCP trust and DSCP priority mappings, plus bounded NP CNP DSCP commands and selected-field ROCE_ACCL configuration; BF4/CX9 adapters retain authorization and capabilities |
| `nvconfig` | Bounded MNVDA envelopes and Ethernet link profile shared by BF3/BF4/CX9, BF3/BF4 CPU profile, and explicit disabled-ROM inventory for models without PCI ROM; callers retain authority |
| `vsc` | BF4/CX9 bounded PCI selector/semaphore, read-only chip discovery and ICMD register transport; register TLV decoder also consumed by BF3 |
| `vpd` | Bounded standard PCI product/part/serial records and read-only checksum encoding |
| `command` | Command queue entries, validated mailbox chains, checksums and completion publication |
| `dma` | Ring geometry, registered-memory translation, access/range checks and UMR preparation |
| `dpa` | Private bounded device-process memory, owner-checked process lifetimes, stale-handle revocation and read/write/execute permissions; prerequisite only, not yet connected to model commands or a DPA execution engine |
| `queue` | CQ/EQ payload-before-owner publication and consumer-distance arithmetic |
| `ethernet` | Packet parsing, checksums, segmentation and RSS hashing |
| `steering` | Masked firmware match comparison and cached nonzero mask spans |
| `hws` | HWS object/STC wire decoding, regular/jumbo tag plans and hashing, metadata operands, and bounded packet-action execution |
| `roce` | Bounded RoCEv1 GRH and IPv4 RoCEv2 RC WRITE/ACK and UD framing with invariant CRC |
| `rc` | Bounded receive-window and cumulative-ACK sequencing, plus adaptive software retry with loss backoff, ACK progress and a separate progress deadline |
| `asynclog`, `commandcapture`, `statistics`, `usage` | Common instrumentation |
| `testdma` | Native DMA test support |

Each model owns capabilities, command dispatch, resource allocation and
lifetime, protection-domain ownership, queue state, interrupts, topology and
lifecycle. The library operates on supplied buffers, memory interfaces and
resource views. Models adapt SDK DMA and errors at their boundary; sharing
translation does not transfer resource ownership into the library.

`hws` is consumed by the BF3 and ConnectX-9 steering adapters. It accepts bound immutable
pattern/ARG bytes, caller-owned packet views and tag caches, and an explicit
source-vport-to-GVMI resolver. The caller supplies frame bounds and optionally a
packet allocator. It has no SDK or device-model dependency. BF3 retains its
command authority, RTC/STC/STE resource maps, reference lifetimes, DMA, counters,
capability policy and forwarding destinations. CX9 owns its independent HWS
command, queue and packet-path integration, including plane-local source identities.
Sharing mechanisms does not grant either device another device's resources or capabilities.

BF3 consumes Ethernet mechanisms and remains Ethernet-only. ConnectX-9 also
consumes RoCE/RC mechanisms. Protocol layout names are developer constants;
unknown names panic, and callers must validate guest command lengths before
using the codec. DMA and mailbox helpers validate guest-provided geometry
and chains before executing the corresponding transfers or dispatch.

Run `go -C devices/mlx5/shared test -race ./...` from the library root. Both model
suites and live stock-driver fixtures cover integration. The TLA+ models in
`spec/rc-recovery` validate bounded sequencing/lifetime properties under the
assumptions recorded there; they do not prove arbitrary implementation code.

See [the cleanup report](../../docs/shared-mlx5-cleanup-report.md) for extraction
scope, validation, source counts and remaining limitations.

`functioncontrol` supplies a small host-enable control-message codec and
challenge/grant state, first consumed by the CX9 ECPF profile. Its version-three
State message carries HCA enable, eswitch administrative policy and adaptive RC
retry policy atomically. Older State messages are rejected; both attachments
must use the matching native package.
It has no SDK or
DMA dependency; the device adapter must authenticate peers before applying
messages. BF3 and CX9 also share its fixed `QUERY_ESW_FUNCTIONS` inventory
response encoder. BF3 retains its existing peer protocol, VF lifecycle and
function-change events; CX9 currently exposes a single PF with zero VFs.

`queue.ReservedReceiveIDs` gives BF3 and CX9 disjoint bounded XRC SRQ/RMP
numbers, matching the stock driver's shared SRQN lookup table. Resource ownership
and teardown remain inside each model.

`peerpacket` supplies the Ethernet wire codec used by BF3 and CX9 peer
transports. It contains no SDK or DMA dependency; each adapter authenticates
peer identity and owns its packet queues.

`functioncontrol.VportSnapshot` carries observed host NIC context and state
with a handshake nonce, bounded UC/MC/VLAN lists and observed current/maximum
general and GENERAL_2 HCA capabilities, plus per-class host packet/byte counters
(version-five wire format, 2936 bytes). Older snapshot
formats are rejected; paired attachments must use the matching package.
CX9 consumes this codec; BF3 retains its existing
richer host-function exchange. It contains no DMA or remote-write operation.

`subfunction` supplies SDK-independent SF command validation, lifecycle rules,
query/event latching and child identity derivation. BF3, CX9 and BF4 retain
allocation, DMA, PCI apertures, queues and forwarding in their own adapters.
See [SF/BF4 integration](../../docs/sf-bf4-integration-report.md).


`privilege` holds the BlueField mode/role policy and host-privilege TLV
validation extracted from BF3. BF3 retains its durable control authority and
state format; BF4 consumes the same policy for its bounded immutable zero-trust
profile. Storage, peer authentication and publication remain device-owned.

`functioncontrol.VFMACPolicy` carries a manager-selected permanent MAC for a VF
slot, including before the VF exists. It is separate from attachment-generation
packet/admin state: configuration persists across VF recreation within the PF
session. Consumers authenticate the sending PF peer, require the current session
nonce and a newer per-slot revision, and validate bounded function numbers and
unicast addresses. The BF4 adapter caches defaults on the host PF and latches them
on the VF's next HCA enable; the codec itself has no DMA or lifecycle authority.

`functioncontrol.VFGUIDPolicy` carries independently selected node/port GUID
defaults, including zero GUID values, using the same authenticated session and
a separate per-slot revision stream. Reserved bytes and unselected values are
validated. BF4 manager readback and host VF creation/HCA reload consume these
defaults; the wire codec does not access guest DMA.

The v4 function-control State snapshot includes Tx Window alongside adaptive retry; old snapshots fail closed.

BF4 and CX9 accept an optional `firmware_inventory` parameter containing a JSON
array of release records (`psid`, canonical `version`, ISO `release_date`).
Supply dates from the corresponding image's verified inventory. MCQI reports a
BCD build date only while the selected PSID and version match a record; unknown
selections report no date. This metadata does not authorize a firmware transfer
or execute the vendor payload. The bounded parser and date encoder live in
`firmware`; `nvconfig.Identity` supplies read-only base MAC/GUID inventory from
the model's existing identifiers and rejects writes.

Independent BF4 and CX9 forwarding planes expose distinct `system_image_guid`
values (Linux `phys_switch_id`). Otherwise, userspace can choose a proxy from
another plane and resolve a repeated context-local uplink index to the wrong
wire. Host functions and SFs inherit their plane's identity; node GUIDs and
firmware base-GUID inventory retain the board identity.

A common switch ID is exposed only when complete shared-FDB support is configured:
all three sibling transports for four-plane CX9, or the BF4 multiport driver
configuration. The driver still has to activate multiport forwarding; explicit
destination VHCA owners and peer sessions remain validated. Independent one- and
two-plane CX9 devices retain separate switch IDs.
`TestPlaneSwitchDomainIdentity` checks manager, host, SF, reset and firmware
inventory behavior; the proxy regression and FDB/HWS destination-owner tests
check plane isolation, and the multiport tests cover shared-FDB forwarding.

RoCE capabilities advertise v1 and v2. Linux owns GID allocation; no device
GID index is aliased or prefilled. Programmed address metadata selects v1
Ethernet/GRH framing or the existing IPv4/UDP v2 framing for RC and UD. UD
receive buffers contain the full v1 GRH or the IPv4 header at offset 20 in
the reserved 40-byte area. IPv6/UDP v2 and multicast remain outside the
bounded transport implementation; unsupported UD address vectors are rejected.

## Parser random metadata

HWS random-number selectors expose the 16-bit parser field at virtual header
bytes 476 and 477. The model generates a value once per packet context,
independent of the frame contents, and preserves it across chained lookups
and copied replication contexts. A private lookup copy carries the value;
returned FTE match state and packet bytes remain unchanged. Both selector
executors apply the programmed mask and reject adjacent reserved fields.

T107 passes its original sampling, offload, ping and representor re-add checks
when parser random support is combined with ordered firmware replication.
Random metadata alone clears the rejected sampling entry but does not repair
the destination-list direction error.

## Firmware replication direction

For an FDB firmware list of FLOW_TABLE destinations, nonfinal copies continue
in RX and the final copy continues in TX. Each branch owns its direction,
packet edits and remaining path allowance. Source-vport match metadata is
preserved; rule population never selects a direction. An explicit FDB RX jump
replaces a prior TX continuation. Sibling transport carries both explicit
directions and rejects contradictory RX/TX flags.

The Linux mlx5 driver documents this ordering in
[`mlx5dr_action_create_mult_dest_tbl`](https://github.com/torvalds/linux/blob/v6.18/drivers/net/ethernet/mellanox/mlx5/core/steering/sws/dr_action.c).
Selecting RX for every copy would incorrectly redirect the final continuation.

## Checkpoint model foundation

The BF4/CX9 shared model can freeze, serialize, validate a detached restore graph,
and resume. The graph codec preserves configuration, queue and steering aliases,
counters, VF policy, SF identities, firmware identity latches and QoS. Hardware
steering allocator indexes are rebuilt before publication. Runtime DMA, peer
links, callbacks and timers come from the destination attachment; they are not
serialized as host capabilities. An invalid graph leaves the destination model
unchanged. Retry clocks exclude the frozen interval.

`Serialize` retains supported model execution state, including buffered network
work. `SerializeConfiguration` uses the same state format but discards NIC-owned
network payloads. It retains queue configuration and completion ownership:
accepted sends can retire without replay, and discarded unacknowledged sends
retire with transport-retry-exceeded (0x15), placing the QP in error and
flushing subsequent work. Applications must recreate affected RDMA connections
after native restore; active connection continuity is not supported. Capture
does not alter the running source.
Neither mode includes device implementation or support-library files. Guest-uploaded
DPA instructions and linked runtime bytes are preserved as simulated memory,
like VM RAM. The pinned device package supplies the implementation and loader
dependencies.

BF4/CX9 native ports register the shared checkpoint adapter. PFs and BF4 VFs
use configuration-only serialization, including allocated DPA/PCC resources.
Active BF4/CX9 multiport and shared-FDB configurations retain their logical
forwarding relationships. Preboot, unfinished firmware operations, incomplete
mode/root transitions, and pending reconnects are rejected explicitly.

Model and function-peer format version 2 belongs to this focused implementation;
it does not accept version 1 from the unpublished foundation or the broad-draft
checkpoint formats. A model graph is bounded
to 1,048,576 nodes and 256 MiB of JSON, sufficient for the advertised 524,288
counter allocation. Both capture and restore enforce these bounds. DPA memory
uses base64 in JSON; the aggregate snapshot limit can therefore be reached before
the native profile's 512 MiB aggregate DPA memory budget. Oversized captures fail
explicitly. A valid single 64 MiB process memory node fits the decoder.

`model/checkpoint_fields.json` and `model/checkpoint_omitted.json` record the
persistence decision for every model field. Tests reject missing decisions.
Regenerate foreign codecs with `python3 model/tools/checkpointgen/foreign.py`,
then the model codec with `python3 model/tools/checkpointgen/generate.py`, from
this directory in the composed source workspace. Generated code and its field
audit are checked in together. The model tests cover state round trips, fresh
DMA bindings, queue/counter identities, malformed-state rejection, and source
preservation in configuration-only mode.


## Native checkpoint lifecycle

The adapter joins each attachment's firmware worker before capture and composes
model, PCI vendor mailbox, function-peer policy and firmware-controller state.
Restore validates every component and destination readiness before publishing
any component. Mailbox semaphore idle time excludes the frozen interval,
including recovery after a rejected freeze. The worker resumes without activating
newly burned firmware over the saved running-firmware identity.

Restored attach callbacks rebind destination DMA, transport and network
capabilities. They preserve saved link-rate programming and policy. Function
peers retain VF inventory during reconnection, but fresh nonces and generations
are required before traffic is admitted. Buffered network packets and old
transport sessions are not replayed. Inactive sibling wiring is checked for
compatibility. Active multiport restore validates the captured sibling pair,
retains root and target leases, and completes a handshake with fresh transport
nonces before forwarding. Old transport packets remain invalid.

The composite JSON uses version 1. Payloads at least 1 MiB are wrapped in a
version-2 gzip envelope, bounded to 64 MiB on the wire and 256 MiB expanded.
Corrupt streams, trailing compressed data and component-layout mismatches fail
before restore commits. These formats are pinned to the device package and do
not promise compatibility with unpublished draft formats.

From a composed source workspace with the usual ROM and DPA-library test assets
prepared, run the adapter and worker tests:

```sh
go test ./devices/mlx5/shared/checkpoint ./devices/mlx5/shared/functionpeer ./devices/mlx5/shared/firmwareworker ./devices/mlx5/shared/firmware ./devices/mlx5/shared/vsc
go test -tags nativecheckpoint ./devices/mlx5/shared/checkpoint -run TestNativeDeviceCheckpointLifecycle
```

The opt-in native test requires Linux, cgo, a C compiler and Python 3. It compiles
the real BF4/CX9 libraries, then exercises their C ABI across every port and BF4
VFs. It does not launch a guest. Full VM restoration with active VFs additionally
requires the frozen-VF runtime support in
[Core MR #341](https://github.com/NVIDIA/vmctl/pull/341); the current library Core
pin predates that runtime integration. The ABI fixture explicitly gates VF
callbacks to test the library adapter independently.
