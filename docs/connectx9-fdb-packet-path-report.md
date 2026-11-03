# CX9 manager FDB packet path, 2026-11-02

## Implemented boundary

Managed host/uplink traffic now enters the ECPF model before transmission.
The function-peer adapter only authenticates and transports frames; its old
unconditional forwarding method has been removed. The ECPF owns the FDB root,
flow tables and destination decisions. Host DMA remains in the host model.

The bounded firmware path supports kernel-owned FDB tables (type 4), groups,
entries, miss-table transitions, root selection/reset, DROP, and single vport
forwarding destinations. Source-vport and source-SQ matches distinguish host,
uplink and manager queue traffic. The modeled destinations are the paired host
PF (0), manager (0xfffe), and uplink (0xffff). This is the existing single-host
profile, not a claim about physical SPX9 port/plane enumeration.

Manager delivery preserves source identity into the NIC RX table, resolves a
manager TIR/RQ, and uses that model's posted receive buffers and completion
queues. Manager SQ sends enter the FDB with the actual SQ number. A firmware
DROP completes the SQ without forwarding; output congestion drops Ethernet
rather than retaining a retry that could cross a later policy update.

Before a root is installed, the existing host/uplink legacy path remains.
With a root installed, misses, DROP and invalid traversal do not fall back to
legacy forwarding. Host-enable revocation overrides both paths. Each callback
drains at most 256 frames from each ingress and releases each owned frame.
Reset removes the FDB with the other HCA resources. Explicit root reset/removal
returns to the legacy path; it is not a persistent deny policy.

`shared/mlx5/steering` now contains the masked match and significant-word
primitives used by both BF3 and CX9. Models retain table ownership, lifetimes,
actions and capability decisions. Legacy mlx5 and the GPU model are unchanged.

## Validation

Model tests program firmware commands and exercise:

- Legacy bidirectional forwarding, FDB miss/drop/forward/restore, and grant
  revocation without replay of packets received while revoked.
- Host/user-context denial of FDB ownership, invalid destination rejection,
  NIC RX destination restrictions and fail-closed missing-root traversal.
- Host-to-manager receive DMA and CQ completion, with no overwrite after the
  posted receive is consumed.
- Actual manager SQ WQEs, source-SQ matching, destination routing and send
  completion for both forwarding and DROP.
- Bounded drain and output-congestion loss without replay.

The shared matcher is checked against a bytewise reference. Shared module race
checks, full BF3 and CX9 module suites, CX9 model/function-peer race checks, and
all three staging tests pass.

The fresh ARM64 KVM fixture on spark4 passed with stock Ubuntu 24.04 kernel
6.8.0-147-generic, rdma-core and perftest. It verified ECPF uplink ownership,
remote vport comparison/MTU changes/access denial, host stop/restart, ECPF driver
unbind/rebind and ECPF VM stop/restart. All **384 stock RDMA WRITEs** completed
(64 per direction at 256, 4097 and 65536 bytes); all six destination byte
comparisons passed. The complete fixture, including cleanup, exited zero.
Buffers remain tmpfs-backed mock GPU data, not physical GPU memory.

This live fixture uses the model-owned legacy path with no FDB installed. It
must not be described as stock switchdev/OVS or live programmed-FDB validation.
The FDB routing and manager DMA assertions above are model tests.

Native package: `c27abb4a412e96dd0ce9f0c0045193fc7f63bda2796ae044affc4a58535a8180`.
Remote evidence: `/home/dt-admin/cx9-fdb/evidence/`.
Local evidence: `/home/awrenn/tmp/cx9-fdb/evidence/`.
No model code changed after this package was built.

## Remaining features and papercuts

- **Stock representor discovery and switchdev/OVS are not enabled yet.** No
  eswitch-manager capability bits were added. FDB ownership remains kernel-only;
  this change does not provide a userspace command for selecting its root.
- Stock mlx5 eswitch setup also needs remote vport address-list observation,
  change-event arming/delivery and management policy operations. The previous
  fixed-context snapshot intentionally cannot pretend those lists are empty.
- Implement those management operations and justify queue/table capacity for
  all representors before advertising capabilities. Then test stock devlink
  switchdev discovery, OVS allow/drop/restore, and RDMA on the steered path.
- FDB replication, FDB counters, ingress ACLs, register-C metadata, header
  modification and hardware steering remain unsupported by this slice.
- General RC retransmission remains unchanged. No new out-of-order recovery
  algorithm or TLA+ claim is introduced.
- Prior driver-log failures, physical GPU registration/DMA, exact PF/plane
  mapping, reset semantics and the two future RTX Pro cards remain tracked in
  `spectrum-x-todo.md` and the preceding reports.
- This run still logged unsupported ACCESS_REG reads, MAD_IFC failures and
  asynchronous CREATE_MKEY failures. Passing the fixture does not qualify those
  paths or imply a clean driver log; captured dmesg is included in the evidence.

Stock-driver references:
[Linux 6.8 eswitch setup](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/eswitch.c),
[representor/FDB setup](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/eswitch_offloads.c).

Changes are local and uncommitted. No Git commands or public writes were used.
