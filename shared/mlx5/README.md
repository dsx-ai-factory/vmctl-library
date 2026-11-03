# Shared mlx5 mechanisms

This independent Go module serves the separate BF3 and ConnectX-9 models.
It does not depend on the generic device SDK or either model. Legacy mlx5
and the mock GPU do not import it. There is no shared whole-device model
and no product-mode flag.

| Package | Responsibility |
| --- | --- |
| `protocol` | mlx5 layouts and field codecs |
| `command` | Command queue entries, validated mailbox chains, checksums and completion publication |
| `dma` | Ring geometry, registered-memory translation, access/range checks and UMR preparation |
| `queue` | CQ/EQ payload-before-owner publication and consumer-distance arithmetic |
| `ethernet` | Packet parsing, checksums, segmentation and RSS hashing |
| `steering` | Masked firmware match comparison and cached nonzero mask spans |
| `roce` | Bounded IPv4 RoCEv2 RC WRITE/ACK framing and invariant CRC |
| `rc` | Bounded receive-window and cumulative-ACK sequencing |
| `asynclog`, `commandcapture`, `statistics`, `usage` | Common instrumentation |
| `testdma` | Native DMA test support |

Each model owns capabilities, command dispatch, resource allocation and
lifetime, protection-domain ownership, queue state, interrupts, topology and
lifecycle. The library operates on supplied buffers, memory interfaces and
resource views. Models adapt SDK DMA and errors at their boundary; sharing
translation does not transfer resource ownership into the library.

BF3 consumes Ethernet mechanisms and remains Ethernet-only. ConnectX-9 also
consumes RoCE/RC mechanisms. Protocol layout names are developer constants;
unknown names panic, and callers must validate guest command lengths before
using the codec. DMA and mailbox helpers validate guest-provided geometry
and chains before executing the corresponding transfers or dispatch.

Run `go -C shared/mlx5 test -race ./...` from the library root. Both model
suites and live stock-driver fixtures cover integration. The TLA+ models in
`spec/rc-recovery` validate bounded sequencing/lifetime properties under the
assumptions recorded there; they do not prove arbitrary implementation code.

See [the cleanup report](../../docs/shared-mlx5-cleanup-report.md) for extraction
scope, validation, source counts and remaining limitations.

`functioncontrol` supplies a small host-enable control-message codec and
challenge/grant state, first consumed by the CX9 ECPF profile. Its version-two
State message carries HCA enable and eswitch administrative policy atomically.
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
