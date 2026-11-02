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
