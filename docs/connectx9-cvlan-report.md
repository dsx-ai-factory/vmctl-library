# CX9 host CVLAN policy, 2026-11-03

## Implemented

The ECPF accepts kernel-owned MODIFY_ESW_VPORT_CONTEXT (0x753) for host vport 0,
with field-select bits 1 (CVLAN stripping) and 3 (CVLAN insertion). Insertion
supports disabled or WHEN_NO_CVLAN mode. Partial updates preserve unselected
policy; QUERY_ESW_VPORT_CONTEXT (0x752) returns the effective context. Policy
survives host disconnect/HCA disable and clears with manager reset.

Requests validate role, UID, vport, size, selectors, reserved bytes, selected
fields and supported modes before changing state. Host-side and nonzero-UID
writes, manager/uplink writes, empty/unsupported field masks, reserved VID 4095,
disabled insertion with a nonzero tag, and unsupported context fields fail
without changing policy. Valid DEVX contexts retain read access.

Host-origin frames acquire one 802.1Q tag before FDB matching if insertion is
active and no tag is present. Existing single C-tags retain their original
priority/VID. Host-destination frames lose one C-tag after destination selection
when stripping is active. Untagged receive traffic is unchanged. Firmware
context order is CFI/PCP/VID; Ethernet tag order is PCP/DEI/VID, so insertion
explicitly converts the upper four bits. Original input storage is not mutated.

Active transformation rejects truncated frames, outer S-tags, nested tags and
frames exceeding the bounded maximum, including insertion expansion. Disabled
policy preserves the previous transparent forwarding behavior. Existing HCA,
admin and uplink gates continue to apply. This policy does not enforce VLAN
membership, reject other customer VIDs, or supply VLAN anti-spoof ACLs.

The command fields follow the Linux v6.8
[mlx5 IFC layout](https://github.com/torvalds/linux/blob/v6.8/include/linux/mlx5/mlx5_ifc.h)
and the stock driver's
[CVLAN setup](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/eswitch.c).
Management capability advertising remains disabled until the remaining stock
setup path is supported. No driver filters were bypassed to enable live writes.

## Validation

Focused model race tests pass. They cover context round-trip and partial updates,
invalid requests leaving state unchanged, authority, host absence, reset,
byte-exact insertion/stripping, PCP/CFI conversion, preservation of existing tags,
source-buffer ownership, malformed/nested/oversized frames, maximum expansion,
policy removal, insertion visible to FDB matching and host HCA gating.

The shared mlx5 race suite, BF3/CX9 full suites, CX9 model/peer race tests and
three staging tests pass on the corrected source.

The final fresh ARM64 KVM spark4 fixture passed with stock Ubuntu 24.04 kernel
6.8.0-147-generic, rdma-core 50.0 and perftest 24.01.0. Topology, inventory,
remote capability/context/list/state queries, host restart, driver unbind/rebind,
and ECPF VM stop/restart all passed. All **384 stock RDMA WRITEs** completed:
64 per direction at 256, 4097 and 65536 bytes, with all six destination byte
comparisons passing. The wrapper exited zero including VM/network cleanup.
The supplementary first fixture also exited zero. The previous intermittent
initial connectivity failure did not recur; its cause remains unresolved.

The live fixture uses disabled CVLAN policy and legacy forwarding with tmpfs
mock-GPU buffers. It does not qualify stock VLAN configuration, tagged RDMA,
live programmed FDB rules or physical GPU DMA. Enabled policy and FDB effects
are validated by model tests.

Final native package:
`03695ecfeba59a0b83fae6826e4052e9867cc485c5566258f2e44ec96200028c`.
Remote evidence: `/home/dt-admin/cx9-cvlan-final/evidence/`.
Local evidence and logs: `/home/awrenn/tmp/cx9-cvlan-final/`.
Supplementary pre-correction fixture: `/home/awrenn/tmp/cx9-cvlan/`.

## Remaining work and papercuts

- Stock representors/switchdev and management capability advertising remain off.
  Uplink NIC context, remaining required ESW context fields, representor capacity
  and live devlink/OVS FDB programming remain outstanding.
- ALWAYS insertion, S-VLAN/QinQ, metadata C0 and VLAN enforcement ACLs are not
  supported. Policy drops use the existing SwitchUnavailable counter; there is
  no dedicated VLAN-policy-drop counter yet.
- A review caught the firmware-versus-wire PCP/CFI layout difference after the
  first regression fixture had been staged. The conversion and byte test were
  corrected locally, then a separate final fixture was staged from corrected
  source. The first run is supplementary evidence only.
- The earlier intermittent post-restart initial connectivity failure remains
  unresolved. Failure-time address/route/neighbor/dmesg diagnostics are retained.
- Repeated kernel-extra package installation and existing ACCESS_REG,
  MAD_IFC/GSI and asynchronous CREATE_MKEY/cache failures remain tracked.
- Mock GPU buffers are tmpfs host RAM. Real GPU registration/DMA, the future
  two RTX Pro cards, GPU selection/address translation and hardware PF/port/plane
  mapping remain open in `spectrum-x-todo.md`.
- This work does not qualify DPA, ASTRA, Xplane or BF4. RC recovery and its TLA+
  model are unchanged. BF3, legacy mlx5 and shared module APIs are unchanged.

Changes remain uncommitted. No direct Git commands or public writes were used.
