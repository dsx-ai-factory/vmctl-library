# Shared mlx5 protocol library

This Go module provides protocol mechanisms for the new BF3 and
ConnectX-9 device models. It is not part of vmctl's generic device SDK.
The legacy `devices/mlx5` and mock GPU do not depend on it.

`protocol` contains the public mlx5 wire layouts and field codec harvested
from the existing model. It provides named field lookup, pre-resolved fields
for hot paths, big-endian field reads and writes, section slicing, and layout
sizes. It owns no model state and currently has no dependencies.

Layout names and field definitions are developer constants, not guest inputs.
Unknown names and invalid output buffers panic as programming errors. Reads
from truncated buffers retain the original codec's zero result; callers must
validate command lengths before interpreting fields. Field offsets and widths
must be valid nonnegative protocol constants.

Each consumer owns capabilities, validation policy, resource state, command
dispatch, topology, and lifecycle. Further extractions should introduce small
mechanism-specific APIs, not a shared whole-device model or product mode flags.

Run `go -C shared/mlx5 test ./...` from the library root. Codec tests compare
aligned and unaligned fields against an independent bit-by-bit reference.

`roce` provides a bounded IPv4 RoCEv2 RC WRITE/ACK packet codec, including
IP lengths/checksum, transport headers, padding, and invariant CRC. It owns
no queues, retransmission policy, memory registrations, or device state.

`rc` implements bounded receive-window and cumulative-ACK sequencing, without
DMA or device policy. `spec/rc-recovery` contains the TLA+ safety/liveness
models, negative variants and a reproducible TLC runner. ConnectX-9 consumes
this mechanism; BF3 remains Ethernet-only.
