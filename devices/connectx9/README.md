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

### Hardware planes

Set `planes: "4"` with `management: ecpf` for four independently owned
host/ECPF pairs: `host`/`ecpf`, `host1`/`ecpf1`, `host2`/`ecpf2`,
and `host3`/`ecpf3`. Each ECPF attachment needs its own fabric network.
Values `"1"` and `"2"` retain their existing behavior and MAC identities.

Plane zero owns board firmware and PCC state. The other ECPFs forward PCC
requests through separate authenticated sessions; host functions cannot use
that path. Planes retain separate forwarding domains, queue ownership, and
host-enable policy.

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

### Experimental four-plane HWS uplink selection

With `planes: "4"`, an HWS `JUMP_TO_UPLINK` action without an explicit
VHCA-owner binding selects its output plane using C1 bits 4–5. This mapping
comes from the captured Weave flows and is an experimental interpretation,
not a verified hardware specification. Explicit owner bindings and ordinary
vport destinations retain their existing behavior. Sibling output uses the
native manager peer channel and does not re-enter the receiving plane's FDB.
An unavailable selected plane drops the packet; it never falls back to the
local wire. Steering tracing records the selection as `uplink_plane`.
