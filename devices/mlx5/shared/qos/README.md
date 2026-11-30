<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Port QoS configuration

`Port` owns one Ethernet port's configuration, shared by the BF4 and ConnectX-9
models. The device adapter owns serialization, port identity, authorization,
capability advertisement and reset lifetime. Kernel ACCESS_REG and MFT register
access use the same state.

Implemented registers are PCAM, QCAM, PBMC, PPTB, PFCC, QTCT, QETCR, QPTS and
QPDPM. ROCE_ACCL (0x402c, 128 bytes) supports selected
`cc_per_plane_en` configuration and `roce_adp_retrans_en` controls. The latter
selects shared `rc.AdaptiveRetry` in BF4/CX9 RC packet execution and propagates
through authenticated function-control snapshots to host PFs and their VFs.
Queries advertise field-select capability bits for these two controls so MFT
read/modify/write requests carry their selection masks. Masked writes preserve
state; reserved
fields and other acceleration controls are rejected. The state belongs to the
authorized port model, survives HCA resource reload, and resets with the model.
It does not imply firmware execution, a running CC algorithm or congestion
packet behavior; the general `roce_accl` capability remains unadvertised.

QUERY/MODIFY_CONG_PARAMS additionally implement protocol 2 selector 8
for CNP DSCP, including six-bit bounds, strict reserved fields and query
readback. Other congestion parameter/status/statistics operations remain
unsupported. Capability masks advertise buffer registers and PCP/DSCP trust only;
shared-buffer pools, firmware buffer ownership, stall controls, cable controls
and combined trust are absent. ETS and priority mapping expose eight classes.

The port has 65,535 cells of 128 bytes. Network buffers start at 4,096 cells
each; two internal buffers are fixed at 1,024 cells each. PBMC writes validate
reserved fields, immutable internal buffers, aggregate capacity and threshold
ordering before changing state. Masked updates preserve unselected PFC,
priority, traffic-class and DSCP entries. HCA resource reload preserves port
configuration; a physical model reset restores factory defaults.

The QoS registers model configuration; the adaptive retry bit additionally
controls RC transport timeouts. They do not implement scheduling, rate
shaping, CNP generation, congestion-driven PFC generation or lossless packet-buffer execution.
The real vendor driver and tools, complete provisioning and Weave traffic must
be qualified separately. The regression suite covers Linux-style query/copy/
write requests, invalid-request atomicity, selectors, lengths and port isolation.

Wire layouts and Linux call patterns follow upstream mlx5 `mlx5_ifc.h`,
`core/port.c`, `core/en_dcbnl.c` and `core/en/port_buffer.c`.

ROCE_ACCL also supports `roce_tx_window_field_select` / `roce_tx_window_en`
(DWORD bit 1, MSB wire offsets 30/62). Queries advertise this selector along
with the implemented adaptive retry and per-plane selectors. Writes apply only
selected fields and reject unsupported nonzero fields atomically. BF4/CX9 route
this control to `rc.TransmitWindow` and propagate it to authenticated host peers;
VF/SF packet execution inherits its owning PF policy.

### CC Probe MP mode: verified contract, packet support pending

The upstream mstflint register definition identifies `cc_probe_mp_mode` as
**probe plane-mismatch handling**, not probe-generation enable:

| Field | Vendor DWORD location | MSB wire offset |
| --- | --- | --- |
| `cc_probe_mp_mode_field_select` | DWORD 0, bit 11 | 20, width 1 |
| `cc_probe_mp_mode` | DWORD 2, bits 20–21 | 74, width 2 |

Mode 0 is `PROBE_ACCEPT`; mode 1 is `PROBE_DISCARD`; 2 and 3 are reserved.
The selector indicates configurability on a query and selects modification on
set. Source: [NVIDIA/Mellanox mstflint register definitions](https://raw.githubusercontent.com/Mellanox/mstflint/master/tools_layouts/adb/prm/hca/ext/register_access_table.adb),
node `roce_accl_reg_ext`.

Attempt 17's native trace contains a 144-byte ACCESS_REG request with a 128-byte
payload beginning `00000800 00000000 00100000`. This is selector=1, mode=1.
The observed failure is already in MFT's preliminary GET (`op_mod=1`), before
it can complete the setter. The captured command uses an allocated tools UID.
`TestCCProbeMismatchConfiguration` covers configuration readback, selected writes,
reserved modes and atomic rejection alongside existing controls. The register
now stores configuration, like CCPerPlane and CNPDSCP; this does not qualify
probe filtering or congestion traffic.

The packet implementation still needs an authoritative way to recognize the
probe and determine its expected plane relative to actual ingress. Ordinary RC
ACKs are not probe packets, and accepting the register without that admission
path would not implement this feature. The current IPv4 RC codec handles writes
and ACKs only. NVIDIA's [ECE reference](https://networking-docs.nvidia.com/doca/archive/3-5-0/enhanced-connection-establishment)
identifies one RTT-probe transport as UD SEND ONLY (`0x64`) to QP `0x10`, but does
not specify the full CCMAD plane/transaction encoding or establish that it is the
format used by this CX9 profile. That transport tuple alone is insufficient.

Before qualifying packet filtering: establish the relevant probe format and plane
association from public sources or validated captures; implement a shared
validated decoder and mismatch policy; hook it into both receive paths with
local/remote policy propagation; test matching/mismatching planes, malformed
probes, ordinary traffic isolation, reset and query/copy/write; then rerun the
unchanged physical suite. Full PCC execution remains a separate dependency.


### Adaptive Routing Force configuration

The public mstflint ROCE_ACCL definition places its selector at DWORD0 bit5
(MSB26) and value at DWORD1 bit5 (MSB58). Query advertises configurability;
selected SET stores the requested policy, masked writes preserve it, and a
reserved field rejects the whole transaction. Attempt18 DMS uses MFT with only
`adaptive_routing_forced_en` in the requested update, so MFT query/copy/write
is covered in both adapters. This is configuration-only: forcing adaptive QP
creation and adaptive packet routing are not implemented or qualified.
