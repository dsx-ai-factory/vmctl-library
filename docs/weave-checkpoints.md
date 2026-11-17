<!-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved. -->
<!-- SPDX-License-Identifier: MIT -->
# BF4 and ConnectX-9 execution checkpoints

BF4 and ConnectX-9 register native checkpoint hooks for Ethernet runtime state.
Build both packages against a compatible Core checkpoint SDK. Already-running
attachments retain their loaded library; rebuilding a package does not add
checkpoint support until those machines are recreated with the new package.
Core must also restore the saved native SR-IOV capacity before validating PCI
configuration during migration (frontend VMState version 2). Enabled VFs also
require Core's optional `VMDeviceOpenVFFrozen` SDK entry point, PF-before-VF
payload loading, and family-wide callback freezing. Rebuild device packages
with that SDK; an older package with enabled VFs receives an explicit error.

The codec preserves guest queue programming, DMA addresses and cursors,
completion/event queues, steering object identities and references, pending
Ethernet work, SF state and observable init segments, VF policy, counters,
QoS, VSC selectors/semaphores,
firmware identity, and the distinction between running and burned firmware.
Transport handles, DMA bindings, callbacks, timers, locks, and function-peer
sessions are reconstructed in the destination process. Restored function peers
negotiate fresh nonces and generations; stale sessions cannot send packets.

Both BF4's coordinated two-port LAG and CX9's four-plane shared FDB retain
mode, root bindings, target leases and steering graphs. Restored siblings prove
their captured pairing before admitting packets with fresh transport nonces;
logical rule leases survive that handoff. Guest CREATE commands are not replayed.
Normal later resets/disconnects still revoke authority. Source capture/resume
leaves existing sessions intact. A second capture waits for reconnect to finish.

Capture rejects unsupported execution engines instead of silently dropping
state. The current limits are:

- Active preboot/NODNIC mode or pending firmware commands/reset/transfer.
- Allocated RDMA queue pairs or DPA/PCC resources.
- Incomplete multiport mode/root transitions or disconnected active siblings.

Enabling RDMA/PCC capabilities does not itself prohibit capture: the guard
checks allocated execution resources. SFs and enabled PCI VFs are supported.
Configured DMA and callbacks belong to the destination frontend after restore.
Do not remove live workload resources just to make capture pass.

`devices/mlx5/shared/tests/checkpoint` exercises real Linux BF4/CX9 switchdev,
active multiport, tenant SF retention and new SF creation after restore. Core's
`integration/stack-freeze-sriov` checks enabled PF/VF topology, independent
function register state, boot ID and guest RAM. These tests do not qualify the
complete Nico orchestration or S-VPC tenant workload.

The GPU model uses an explicit **reset-to-blank** restore policy. Capture and
source resume leave its existing fabric observations intact. Restore clears
volatile fabric status/generation and restarts discovery, retaining configured
identity and wiring. It does not preserve an established GPU fabric session.
The power reset controller also participates: it joins its watcher while
frozen and resumes it without changing the daemon-owned power state.

Use the normal `vm stack snapshot` and `vm stack restore` commands. Snapshots
require stack-owned supported networks and the exact image/device identities.
Snapshots contain guest memory and credentials; retain them privately.

## Maintaining the shared model codec

`devices/mlx5/shared/model/checkpoint_fields.json` selects explicit data fields;
`checkpoint_omitted.json` records why every remaining field is omitted. The
schema regression checks these selections against the actual Go structs.
After a state type changes, review both files and regenerate with:

```sh
python3 devices/mlx5/shared/model/tools/checkpointgen/generate.py
```

The generated serializer preserves graph aliases and cycles without copying
runtime locks/atomics. Deserialization validates a detached graph, resource
indexes and attachment identity before publishing changes. Add a behavioral
roundtrip test for every newly supported execution engine.
