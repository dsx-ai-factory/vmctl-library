# CX9 ESW/FDB capability discovery, 2026-11-03

## Implemented

The ECPF answers QUERY_HCA_CAP groups 8 (ESW flow tables) and 9 (ESW), for both
current and maximum modes. Valid kernel and DEVX contexts can read these local
capabilities. The host profile continues to reject these groups. Reserved input
fields and invalid sizes are rejected. General eswitch_manager,
vport_group_manager and vhca_resource_manager flags remain disabled.

ESW reports the implemented CVLAN strip, insert-if-absent, ECPF-vport presence
and function-change event features. It does not report S-VLAN, ALWAYS insertion,
merged eswitch, remote GUID modification or metadata features.

The FDB section reports firmware table creation/modification/root/miss support,
one destination, the existing outer-header match subset and source-eswitch-port
matching. ACL sections, extended fields, HWS/ICM addresses, metadata, tunnel
reformatting, decapsulation, per-rule VLAN actions and counters remain zero.
The shared mlx5 library gains only wire-layout definitions; behavior remains in
CX9. BF3 and legacy mlx5 behavior are unchanged.

## Capacity assessment

The replies describe existing bounded allocation, without raising limits:

- 64 live FDB tables, independently budgeted from NIC tables.
- Table address space up to 2^16 positions and levels 0 through 127.
- At most 4096 installed entries per table, with one forwarding destination.
- The current generic NIC object allocator remains 64 objects per kind. This
  slice does not qualify the aggregate stock representor queue budget.

The Linux v6.8 slow-path FDB sizing formula is
`2 * (total_vports * 32 + 256) + total_vports * 2 + 2`.
For three modeled vports, that is 712 entries, rounded to a 1024-position table;
for two, it is 646, also rounded to 1024. Both fit the bounded table sizes.
This arithmetic is only a table-budget check, not proof of complete stock
representor setup: queue counts, additional tables, ACL requirements, kernel
vport enumeration and setup commands still need live qualification.

Sources: [Linux IFC layouts](https://github.com/torvalds/linux/blob/v6.8/include/linux/mlx5/mlx5_ifc.h)
and [stock slow-path FDB allocation](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/eswitch_offloads.c).

## Validation

Focused model race tests pass. They compare current/maximum replies and DEVX
reads, check unsupported sections remain zero, reject malformed queries and
host-role access, and confirm general management flags stay disabled. The table
test allocates the advertised 64 FDB tables at maximum size/level, verifies
exhaustion, deletes and replaces a table, allocates a NIC table independently,
and rejects oversized and out-of-range-level tables.

The shared mlx5 race suite, BF3/CX9 suites, CX9 model/peer race tests and three
staging tests pass. A fresh ARM64 KVM spark4 fixture passed with stock Ubuntu
24.04 kernel 6.8.0-147-generic, rdma-core 50.0 and perftest 24.01.0.
The live fixture uses the existing
custom read-only DEVX probe linked to stock rdma-core to compare all 4096 bytes
of current/maximum capability replies, check profile fields/zero sections,
reject host access, and recheck replies after host restart. The stock RDMA
fixture then exercises the existing managed data path. All capability and
restart checks passed. All **384 stock RDMA WRITEs** completed (64 per direction
at 256, 4097 and 65536 bytes), with all six destination byte comparisons passing.
Driver unbind/rebind and ECPF VM stop/restart passed; the wrapper exited zero
including temporary VM/network cleanup. The previous intermittent initial
connectivity failure did not recur; its cause remains unresolved.

Native package: `c59617fce6cd927939adece468e74fd16ebc2d854a3fdccc0c3d7cf5481fb7dc`.
Remote evidence: `/home/dt-admin/cx9-switchcaps/evidence/`.
Local evidence and logs: `/home/awrenn/tmp/cx9-switchcaps/`.

## Remaining work and papercuts

- This supplies capability discovery, not stock representor/switchdev enablement.
  Required ACL/context operations, complete queue/resource budgeting and live
  devlink/OVS rule installation remain outstanding. Unsupported capability bits
  must stay zero instead of enabling paths that only partly work.
- Maximum table address space differs from the installed-entry budget; consumers
  must honor both. Table exhaustion/reuse is model-tested, not guest-stressed.
- CVLAN and programmed FDB packet effects remain model-tested; stock transfers
  use legacy forwarding with CVLAN disabled and tmpfs mock-GPU buffers.
- The earlier intermittent post-restart connectivity failure remains unresolved.
  Failure-time diagnostics, repeated kernel-extra installation and existing
  ACCESS_REG, MAD_IFC/GSI, CREATE_MKEY/cache log failures remain tracked.
- Physical GPU DMA, the two future RTX Pro cards, GPU selection/address mapping
  and real PF/port/plane topology remain open in `spectrum-x-todo.md`.
- No DPA, ASTRA, Xplane or BF4 qualification. RC recovery/TLA+ are unchanged.

Changes remain uncommitted. No direct Git commands or public writes were used.
