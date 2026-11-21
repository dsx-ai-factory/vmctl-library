<!-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved. -->
<!-- SPDX-License-Identifier: MIT -->
# CONNECTX9 Weave device

This independent native device model was qualified with the two-node Weave
fixture. Common packet/HWS, RDMA, queue, memory, PCC and SF mechanisms are
provided by `devices/mlx5/shared`; firmware transfers use `devices/mlx5/shared/firmwareworker` and packet
rewrites use the existing `docaflow` module. The frontend and per-function
resource maps remain device-specific.

See [qualification and prerequisites](../../docs/weave-devices.md) for the
measured results, compatible Core requirement, remaining startup defects, and
exact tested package digests. This is a draft integration, not a claim of full
hardware compatibility. Vendor NIC firmware payloads are not executed.

```sh
python3 scripts/stage-weave-device.py connectx9 --core /path/to/compatible/core
vm devices build build/connectx9/cmd/connectx9
```

The native descriptor is implemented in [cmd/connectx9](cmd/connectx9); model behavior
and regression tests are in [model](model). Local fixture definitions under
[tests](tests) record earlier focused probes; the companion `examples/weave`
workflow supplies the full upstream Weave reuse test.

The local `model` package selects this device’s profile of `devices/mlx5/shared/model`.
Run `scripts/test-weave-devices.sh` with compatible Core sources to exercise
both profiles, shared peer transport and staged native builds.

### Resource capacities

The [shared resource parameters](../mlx5/shared/RESOURCE_LIMITS.md) configure
steering pools, counters, queues, memory registrations, and table capacities.
STC capacity defaults to 16,384 slots.

### Hardware planes

Set `planes: "4"` with `management: ecpf` for four independently owned
host/ECPF pairs: `host`/`ecpf`, `host1`/`ecpf1`, `host2`/`ecpf2`,
and `host3`/`ecpf3`. Each ECPF attachment needs its own fabric network.
Values `"1"` and `"2"` retain their existing behavior and MAC identities.

Plane zero owns board firmware and PCC state. The other ECPFs forward PCC
requests through separate authenticated sessions; host functions cannot use
that path. Each function retains its queue ownership and host-enable policy.

Four-plane ECPF devices also provide authenticated multiport sessions between
every pair of managers. The shared-switch capabilities are advertised only when
all three peer transports provide packet metadata and acknowledged root-table
bindings. The driver must enable multiport mode; common switch IDs alone do not
activate it. Rules can explicitly address another manager's VHCA owner, while
root references and destination lifetimes remain scoped to each peer session.
The four-plane model and transport have local regression coverage. In the
Spark4 lab, the stock driver activated single-FDB MPESW and OVS used the same
e-switch manager for all four uplinks and the host representor. A controlled
plain-UDP test delivered 200/200 packets on each plane with DOCA offload. The
Nico/Weave VXLAN regression then delivered 3,836/3,836 packets on rail 3 across
four cases, starting each plane first before joining the other three flows;
receiver DOCA offload was verified in every case. After deploying the same
package to all 16 cards, all eight rails passed bidirectional HTTP and full-MTU
ICMP, followed by 48/48 steady-state packets. RDMA WRITE passed 48 payload
comparisons (256, 4,097, and 65,536 bytes in both directions on each rail; 3,072
writes). These are retained-stack functional probes, not full upstream physical
suite, isolation, throughput, or GPUDirect qualification. BF4 tenant HTTP/MTU
and DPF operational health also passed after restoring VFs and HBN attachments;
the run does not qualify persistent boot setup.

A nested-KVM Ubuntu guest has probed eight four-plane cards (32 ECPF
functions), with `mlx5_core` bound and unique physical MACs on every plane.
Each function also activated an SF with its own Ethernet endpoint and a separate
representor using stock `devlink`.
The SF BAR uses a 64-bit aperture so this topology fits the guest PCI memory
map. SF reads use model callbacks: mapping every SF initialization page
separately exceeds QEMU's memory-section limit at this scale.
A separate two-guest x86/KVM test exercised 64 ECPF functions across 16 cards:
all 32 paired links carried bidirectional MTU-9000 traffic with the expected
peer MAC. Disabling one link left the other 31 reachable; that link recovered
when re-enabled. Configure switchdev before sending manager traffic, and move
the whole devlink device when using network namespaces so its netdev and
devlink namespaces remain aligned.

Multi-domain PCI placement and Nico ASTRA fabric acceptance remain pending.

The staging helper embeds the pinned public FlexIO 26.01.3154 CP application
library through `devices/mlx5/shared/dpalibrary`. It verifies both the Debian
package and extracted library hashes. `dpa_libraries: libflexio-al-cp.so` selects
these embedded bytes; no per-device filesystem provisioning is required.

### Optional packet telemetry

Set `parameters.profiling: "true"` to enable the shared mlx5 profiler and packet
counters (disabled by default). The device logs its loopback-only profiler URL
on attachment. `GET /debug/mlx5/stats` returns per-attachment counter groups;
`/debug/pprof/` supports the same bounded captures as mlx5, and
`/debug/mlx5/commands?seconds=1` captures a bounded firmware-command window.
The listener closes when its final attachment closes.

Compare counter snapshots immediately before and after a probe. Model groups
include receive queue/buffer failures and switch forwarding failures. `peer/pf`
and BF4 `peer/vf/<number>` groups add queue occupancy, overflow, readiness,
stale VF generation, and discard accounting. Send rejections/waits are distinct
from packet drops because callers may retry them. Counters are cumulative and
sampled independently; they are not per-packet traces or proof that every possible
drop in the external fabric is covered.

### Filtered steering diagnostics

With `profiling: "true"` and `state_dump: "true"`, set
`steering_trace: "10.137.0.212,10.137.0.214,42424"` to capture IPv4 ICMP echo
requests matching source, destination and decimal ICMP ID (including VXLAN).
The loopback `/debug/mlx5/state` endpoint includes `packet_traces`: ingress
metadata, actual RTC keys/hashes and hits, action results and managed dispatch.
Tracing is off by default, retains at most eight evaluations per model and 256
events per evaluation, and includes up to 128 packet bytes per state event.
Snapshots copy the trace on the device event loop. Restarting the device clears
the capture budget; use a unique ping ID to avoid consuming it with other tests.

For UDP, use `steering_trace: "10.137.0.212,10.137.0.214,udp:49000"`.
This matches the destination port and retains the latest eight evaluations,
allowing warm flows to be sampled without a restart. UDP records include the
source and destination ports. Each state event exposes `register_a`,
`register_b`, and `registers_c` (C0 through C7 in order).

Set `rule_trace: "true"` with the same `profiling` and `state_dump` prerequisites
to record submitted HWS STC commands and GTA WQEs alongside their parsed
descriptors/actions in `rule_submissions`. This is independent of the packet
trace filter: it captures programming, not the DOCA Flow C API. Each record
contains a sequence number, owner UID, resource ID/offset, raw bytes and the
actual parsed result. GTA records include the installed STC contexts, destination
owner/vport, metadata edits, jump targets and reparse flags. Status distinguishes
`rejected`, `prepared` (not yet installed), and `committed`. Pattern/ARG payload
contents and legacy flow commands are outside this log's scope.

Capture is off by default. Each model retains the latest 1,024 submissions;
`total` and `evicted` expose history loss. Raw input is capped at 144 bytes (the
complete valid STC command; GTA is 128 bytes), with oversized rejected inputs
marked `raw_truncated`. Snapshot copies are collected on the device event loop
and served through the existing loopback state endpoint.

### Four-plane HWS uplink selection

Shared-FDB forwarding uses explicit VHCA destination ownership to select a
sibling function. An unqualified `JUMP_TO_UPLINK` uses the executing function's
local wire. C0/C1 packet metadata does not select an implicit output plane.

For ARP register diagnostics, `steering_trace: "100.105.0.215,100.105.0.214,arp"`
records requests and replies between those endpoints in either direction. The
latest eight evaluations include the ARP opcode, packet prefix, and A/B/C0–C7
registers. It requires the existing opt-in `state_dump` and `profiling` settings.

The November 13 retained-stack comparison on Spark4 bypassed both heuristics on
all 16 CX9 boards. All four first-plane orders used their expected wires with
DOCA offload present (3,871/3,872 packets; only the first cold packet was lost
before the fabric). A plane-3-first repeat passed 963/963. All eight rails passed
bidirectional HTTP, 48/48 steady full-MTU pings, and 48 RDMA payload comparisons
covering 3,072 writes. ARP replication matched the previous baseline. These
results support removing the heuristic from this shared-FDB configuration;
they do not qualify non-multiport configurations or the full upstream suite.
The register heuristics, experimental switches, and dedicated sibling-uplink
channel have now been removed. The physical results above used the bypass build;
the removal is additionally covered by model regression tests.

## Execution checkpoints

See the [shared mlx5 checkpoint contract](../mlx5/shared/README.md#checkpoint-model-foundation)
for preserved state, freeze/restore ordering, and execution-mode limits. Live
qualification fixtures cover [multiport and tenant SFs](../mlx5/shared/tests/checkpoint/README.md)
and [RDMA reconnection after checkpoint restore](../mlx5/shared/tests/checkpoint-rdma/README.md).
