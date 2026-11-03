# CX9 owner-qualified vport destinations, 2026-11-03

## Implemented

Stock mlx5 SQ-to-uplink rules use destination bytes `0000ffff80000002`: vport
0xffff, owner-valid set, eswitch owner VHCA 2. Existing common validation already
checked a flagged owner against the local VHCA, but the vport-specific check
then rejected every nonzero owner trailer. That contradiction is removed.

Kernel-owned ECPF FDB rules now accept either an unqualified destination with
zero owner bytes or a destination explicitly qualified by the local ECPF VHCA.
Foreign VHCA IDs, unflagged nonzero owner IDs, reserved bits/bytes and unknown
vports are rejected. The owner identifies the eswitch containing the vport, not
the host destination's VHCA. It does not permit cross-VHCA DMA or grant DEVX
FDB write authority. Host HCA/admin gates and source-vport/SQ matching remain.
No capability bits, shared module APIs, BF3 or legacy mlx5 behavior changed.

## Validation

Focused model race tests and the full shared mlx5 race, BF3/CX9, CX9 model/peer
race and three staging tests pass. Model tests forward through explicitly
qualified uplink and host destinations, verify source SQ matching and host HCA
gating, and reject malformed/foreign qualifiers, unknown vports and DEVX writes.
Rejected updates leave the installed rule and forwarding intact.

An isolated controller-only spark4 package enables general management flags
only in its scratch source copy. Its raw command trace shows two stock
SET_FLOW_TABLE_ENTRY requests ending in `0000ffff80000002` returning status 0.
The previous SQ forwarding-rule rejection is absent. However, devlink still
exits 255 and the guest faults at `devl_port_health_reporter_create`, with
`mlx5e_vport_vf_rep_load` on the stack. Accepting the SQ rules did not eliminate
the reporter failure; a successful switchdev transition is not claimed.

The probe wrapper bounds graceful teardown to 30 seconds, then uses `vm kill`
on only its temporary controller if necessary. That fallback ran after this
guest fault; final stack-down and wrapper exited zero. The successful wrapper
status means evidence collection and cleanup completed, not that devlink passed.
Experimental evidence and scripts: `/home/awrenn/tmp/cx9-ownerprobe/`, with
matching remote evidence under `/home/dt-admin/cx9-ownerprobe/evidence/`.

The normal-profile fresh ARM64 KVM spark4 fixture passed with stock Ubuntu
24.04 kernel 6.8.0-147-generic, rdma-core 50.0 and perftest 24.01.0. All **384
stock RDMA WRITEs** completed (64 per direction at 256, 4097 and 65536 bytes),
with all six destination-buffer comparisons passing. Capability queries, host
restart, driver unbind/rebind and ECPF VM stop/restart passed. The wrapper
exited zero including VM/network cleanup. The earlier intermittent initial
connectivity failure did not recur; its cause remains unresolved.

Normal native package: `e00b870f652288d397ae5fccf66ec654ffdf7a07e6425b3e7dcd05949522bc1f`.
Regression evidence/logs: `/home/awrenn/tmp/cx9-owner/` locally and
`/home/dt-admin/cx9-owner/evidence/` on spark4.

## Remaining work and papercuts

- Diagnose the devlink-port health-reporter NULL dereference against the exact
  Ubuntu guest kernel source/backports. Upstream v6.8 devlink-port allocation is
  conditional on vport type; do not infer that a current upstream implementation
  exactly matches the guest. [Upstream devlink_port.c](https://kernel.googlesource.com/pub/scm/linux/kernel/git/torvalds/linux/+/v6.8/drivers/net/ethernet/mellanox/mlx5/core/esw/devlink_port.c).
- Remote vport statistics remain unsupported; the experimental guest logs
  QUERY_VPORT_COUNTER failures. Complete representor resource budgeting,
  host grant/startup ordering and stock devlink/OVS forwarding remain unqualified.
- Normal general management advertising stays disabled. The fixed forwarding
  rule was installed by stock software only in the isolated experiment.
- The earlier intermittent initial connectivity failure, kernel-extra install
  cost, ACCESS_REG, MAD_IFC/GSI and CREATE_MKEY/cache failures remain tracked.
- Normal RDMA uses legacy forwarding, CVLAN disabled and tmpfs mock-GPU buffers.
  Real GPU DMA, future RTX Pro cards, GPU selection/address mapping and real
  PF/port/plane topology remain open. No DPA/ASTRA/Xplane/BF4 qualification.

Changes remain uncommitted. No direct Git commands or public writes were used.
