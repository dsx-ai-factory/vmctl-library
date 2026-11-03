# CX9 stock slow-path FDB levels, 2026-11-03

## Reproduced command and fix

A controller-only experimental package enabled management discovery and captured
firmware requests while stock devlink attempted switchdev. The failing
CREATE_FLOW_TABLE request is:

```
09300000000000000000000000000000040000000000000000b80010000000000000000000000000000000000000000000000000000000000000000000000000
```

This is an FDB table (type 4), level 184, log_size 16. It was rejected because
the model applied the NIC limit of levels 0–127 to FDB tables too. It was not
table-count exhaustion or unsupported table size. Linux allocates separate FDB
priority ranges before its slow-path table; see
[fs_core.c](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/fs_core.c)
and [slow-path allocation](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/eswitch_offloads.c).

A single model helper now supplies both command validation and capability
replies: the ECPF FDB accepts levels 0–254, while NIC tables retain 0–127.
The profile advertises max_ft_level 255 for FDB and 128 for NIC, matching its
exclusive limits. Level labels do not preallocate tables. The 64-table budget,
65536-position table address space, 4096 installed-entry budget and destination
limits are unchanged. Host authority, kernel FDB ownership and rule ordering
checks remain in effect. General management flags remain disabled in the normal
profile. No changes to BF3, legacy mlx5 or shared module behavior.

## Validation

Focused model race tests pass. The new regression replays the exact captured
request, installs a rule and root, and verifies byte-exact host-to-uplink
forwarding at level 184. The same request as a NIC table fails. Existing capacity
tests exercise the maximum valid FDB level, reject level 255, verify table
exhaustion/reuse and independently allocate a NIC table at its valid limit.

The full shared mlx5 race suite, BF3/CX9 suites, CX9 model/peer race tests and
three staging tests pass. The fresh ARM64 KVM spark4 fixture passed with stock Ubuntu 24.04 kernel
6.8.0-147-generic, rdma-core 50.0 and perftest 24.01.0. All **384 stock RDMA
WRITEs** completed (64 per direction at 256, 4097 and 65536 bytes), with all six
destination-buffer checks passing. Capability queries, host restart, driver
unbind/rebind and ECPF VM stop/restart passed. The wrapper exited zero including
VM/network cleanup. The earlier intermittent initial connectivity failure did
not recur; its cause remains unresolved.

Normal native package: `7109318e51111afa1ebabba1b8c44b4d8d787c73b39e2e78b023dc250402a092`.
Regression evidence/logs: `/home/awrenn/tmp/cx9-fdblevel/` locally and
`/home/dt-admin/cx9-fdblevel/evidence/` on spark4.
Original and corrected controller-only probe evidence and reproduction scripts:
`/home/awrenn/tmp/cx9-fdbprobe/` and `/home/awrenn/tmp/cx9-fdbprobe-fixed/`, with
matching directories on spark4.

The corrected controller-only probe accepts the captured level-184 FDB creation
and reaches host representor creation (`ens18nc1pf0`). The stock devlink request
exits 255 and the guest logs a kernel NULL dereference in
`devl_port_health_reporter_create`, called by `mlx5e_vport_vf_rep_load` during
`mlx5_eswitch_enable_pf_vf_vports`. This is a failed experiment, not a successful
mode transition. Both raw firmware requests and the complete kernel stack are
preserved. This guest fault is confined to the experimental VM. Graceful stack teardown
stalled after the fault; its evidence was saved, then `vm kill` force-stopped
only that temporary controller and a follow-up stack-down completed cleanup.
The probe wrapper exited 1 during interrupted graceful teardown. The original
controller-only reproduction wrapper exited 0 while recording devlink failure.

Before the fault, SET_FLOW_TABLE_ENTRY is rejected for an SQ forwarding rule.
Its destination bytes are `0000ffff80000002`: uplink vport 0xffff with the
VHCA-owner-valid field and owner 2. Existing destination validation requires the
trailing bytes to be zero. Supporting a validated local-owner selector needs
explicit ownership semantics and tests; it must not silently accept arbitrary
cross-VHCA destinations. Remote QUERY_VPORT_COUNTER also remains unsupported.
The kernel reporter fault requires a separate devlink-port lifecycle diagnosis;
no causal claim tying it to the rejected forwarding rule is made.

## Host readiness and remaining work

Linux calls host_pf_enable_hca only after its PF vport and representor setup
succeeds (mlx5_eswitch_enable_pf_vf_vports). Consequently the experimental host
readiness timeout cannot be resolved by assuming that ECPF probe success alone
should grant host access. The management path must successfully finish setup;
no unconditional grant bypass was added. The exact remaining cause will be
tracked from the corrected probe.

- Stock representors/switchdev and live devlink/OVS FDB forwarding remain
  unqualified. Remaining failures are captured above; management stays disabled.
- Complete representor queue/resource budgeting remains open. More valid table
  levels do not imply more queue or installed-rule capacity.
- Normal regression uses legacy forwarding, disabled CVLAN and tmpfs mock-GPU
  buffers. The programmed high-level FDB path is model-tested.
- Earlier intermittent initial connectivity failure, repeated kernel-extra
  setup cost, and ACCESS_REG/MAD_IFC/GSI/CREATE_MKEY cache errors remain tracked.
- Real GPU DMA, future RTX Pro cards, GPU selection/address mapping and hardware
  PF/port/plane topology remain open. No DPA/ASTRA/Xplane/BF4 qualification.
- The raw command capture is temporary instrumentation in isolated scratch
  source copies, not production tracing of every command.

Changes remain uncommitted. No direct Git commands or public writes were used.
