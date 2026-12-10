<!-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved. -->
<!-- SPDX-License-Identifier: MIT -->
# BF4 Weave device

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
python3 scripts/stage-weave-device.py bf4 --core /path/to/compatible/core
vm devices build build/bf4/cmd/bf4
```

The native descriptor is implemented in [cmd/bf4](cmd/bf4); model behavior
and regression tests are in [model](model). Local fixture definitions under
[tests](tests) record earlier focused probes; the companion `examples/weave`
workflow supplies the full upstream Weave reuse test.

The local `model` package selects this device’s profile of `devices/mlx5/shared/model`.
Run `scripts/test-weave-devices.sh` with compatible Core sources to exercise
both profiles, shared peer transport and staged native builds.

## Resource capacities

The [shared resource parameters](../mlx5/shared/RESOURCE_LIMITS.md) configure
steering pools, counters, queues, memory registrations, and table capacities.
STC capacity defaults to 8,192 slots.

## ARM64 network boot

Before building BF4, generate its pinned open-source iPXE option ROM:

```sh
bash devices/mlx5/cmd/mlx5-device-uefi/build-rom.sh 15b3a2df
```

The primary `host` function exposes this driver-only ROM to stock AAVMF.
UEFI can then use the BF4 SNP interface for network boot. The ROM does not
change boot policy: arm network boot through the bound BMC before starting
the host. Ordinary disk-first starts may load the ROM without connecting its
network driver. Nico-managed resets use the BMC’s saved HTTP-first boot order.
The other host function and DPU functions do not expose a ROM. Building the
device without the generated ROM fails with the generation command. See the
[shared ROM workflow](../mlx5/cmd/mlx5-device-uefi/README.md) for the compiler,
firmware, source-distribution, and DHCP requirements.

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

For ARP register diagnostics, `steering_trace: "100.105.0.215,100.105.0.214,arp"`
records requests and replies between those endpoints in either direction. The
latest eight evaluations include the ARP opcode, packet prefix, and A/B/C0–C7
registers. It requires the existing opt-in `state_dump` and `profiling` settings.

## Execution checkpoints

See the [shared mlx5 checkpoint contract](../mlx5/shared/README.md#checkpoint-model-foundation)
for preserved state, freeze/restore ordering, and execution-mode limits. Live
qualification fixtures cover [multiport and tenant SFs](../mlx5/shared/tests/checkpoint/README.md)
and [RDMA reconnection after checkpoint restore](../mlx5/shared/tests/checkpoint-rdma/README.md).

## Optional paired-host introspection

`parameters.host_introspection: "true"` explicitly enables read-only paired-host
memory introspection for this device. It is disabled by default; both the host
and DPU attachments must use the same enabled device configuration. Enabling
it trusts software on the manager DPU with access to the paired host's DMA-readable
RAM. Bus mastering, IOMMU mappings, function ownership and RAM-only access still
apply. This is a broad device-level grant, not isolation between DPU processes.

User QPs must register an owned crossing key and remain within that key's
`start_addr`/`len` range (or its explicitly registered whole-address-space range).
The advertised physical target key is for crossing-key registration; using it
directly as a user-QP remote key is rejected. Host writes remain unsupported.
Reads retry dropped frames every 100 ms and fail after a five-second operation
deadline, producing an error completion and releasing the shared copy channel.

Owned user registrations require local-read permission whenever remote-read is
requested, including UMR permission updates. Kernel registration behavior is
unchanged. Bounded indirect KLM support is advertised only in BF4 user-context
capability queries, not kernel UID 0 or ConnectX-9 queries.

VUIDs are stable software identities. The first VF uses the suffix `VF0`, matching
the model's zero-based PCI VF index; this spelling is not a claim of identical
physical-firmware VUID formatting.
