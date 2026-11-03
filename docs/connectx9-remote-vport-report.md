# CX9 remote host vport observation, 2026-11-02

## Implemented boundary

The ECPF can query its paired host PF's fixed NIC vport context and vport state
through QUERY_NIC_VPORT_CONTEXT (0x754) and QUERY_VPORT_STATE (0x750), using
`other_vport=1`, vport zero and modifier zero. Queries use the stock kernel and
rdma-core DEVX interface. Host PFs cannot query another vport, and unknown or
destroyed DEVX contexts are rejected. No switchdev capability is advertised.

The host model publishes its own observed context through a bounded message in
`shared/mlx5/functioncontrol`. The message carries the 256-byte firmware context,
admin/link state and current handshake nonce. Runtime membership authenticates
the sender; the nonce rejects observations from an older host-control session.
The ECPF caches the observation on its own frontend thread. It never borrows
host DMA or reads guest memory to answer a query.

Updates coalesce while the transport is full. Initial publication waits for a
real model observation. Host changes to HCA lifecycle, NIC vport settings and
port registers notify the frontend so it can publish updated state. The cache
is eventually consistent with those notifications; it is not a synchronous
cross-VM call. A manager reset or observed host disconnect invalidates the
cache, and queries return bad-resource status until a fresh observation arrives.
A new handshake republishes state even when the context itself has not changed.
An in-place host endpoint reset also clears publication readiness, so the model
must supply a new observation before anything is published under the new nonce.

The remote query reports link down while the manager's host-enable gate is
closed. Querying fixed context does not grant remote writes or a DMA capability.
Remote address-list queries, counter queries, other function IDs and state
modifiers remain unsupported. The fixed context returns no appended address
list, matching the local fixed-size query.

## Validation

Local tests pass for snapshot wire validation, unknown/stale senders and
handshakes, transport backpressure/coalescing, initial publication, reset,
disconnect, DEVX context lifetime, role restrictions, remote command bounds and
query responses. Complete CX9 module tests and function-peer/model race tests
also pass.

The read-only C probe in `tests/ecpf/query-vport.c` uses unmodified libmlx5 and
libibverbs. The fixture compares the host's local query against the ECPF's
remote query, changes host MTU using stock `ip`, stops/restarts the host and
checks withdrawal/republication. It then runs the existing driver-lifecycle and
RDMA transfer checks through the ECPF-owned uplink.

The fresh ARM64 KVM run on spark4 passed local/remote comparison, permanent MAC
and MTU observation, host access denial, host stop/restart and stock ECPF driver
unbind/rebind. All **384 stock RDMA WRITEs** completed: 64 operations per
direction at 256, 4097 and 65536 bytes, with all six destination byte comparisons
passing. Buffers use the existing tmpfs mock-GPU backing; this does not validate
physical GPU registration or DMA.
ECPF VM stop/restart also revoked and restored traffic. The complete fixture
exited zero, including removal of its temporary VMs and Ethernet segment.

The native package tested was
`a587a028d6feec460f167c7b958775922ea263592e2d6d5315e971886ed8d8ab`.
The final in-place host-reset publication guard was added after that build and
validated by the endpoint race regression and complete CX9 module tests; it is
not included in that live package. Full VM restart was exercised live.
Remote evidence: `/home/dt-admin/cx9-vport/evidence/`.
Local evidence: `/home/awrenn/tmp/cx9-vport/evidence/`.

## Papercuts and remaining features

- Successful transfers do not mean a clean driver log. Captured dmesg still
  reports unsupported ACCESS_REG reads, MAD_IFC/GSI QP setup failures and
  asynchronous CREATE_MKEY failures (including host cache requests returning
  no-resources). These require separate capability/resource accounting work;
  this run did not establish their root causes or fix them.
- Ubuntu clears `/tmp` on host reboot. The fixture must recopy its probe and
  RDMA buffer helper after restart. The first run passed comparison, MTU update,
  access denial and withdrawal, then failed because the test executable was
  gone. This was a fixture failure, not a failed firmware query.
- The first failed run also reported a timeout during automatic controller
  shutdown. Subsequent inspection confirmed that cleanup removed the process
  and VM record; no orphan remained. Preserve the timeout as a runtime papercut.
- NIC context MTU includes 22 bytes beyond the host netdev MTU in this profile:
  netdev 4096/2048 produced observed values 4118/2070 on both functions.
- Snapshot state is observed, not manager policy. Remote MODIFY_VPORT_STATE and
  MODIFY_NIC_VPORT_CONTEXT remain rejected. Linux 6.8's general DEVX command
  path permits these read queries, but does not admit MODIFY_VPORT_STATE.
  Real manager writes must be exercised through the stock kernel's management
  paths as those capabilities are implemented; do not bypass its command filter.
- Representor queues, remote vport address lists/counters, FDB steering and
  eswitch capability advertising remain open. This is the discovery prerequisite
  for that work, not a functioning switchdev or Xplane implementation.
- Next: connect manager-owned receive/transmit queues and shared FDB actions to
  the existing ECPF-owned packet path, then validate stock switchdev/OVS
  discovery and allow/drop/restore traffic before rerunning RDMA.
- Physical GPU registration/DMA, exact PF/port/plane mapping and full HCA reset
  semantics remain tracked in `spectrum-x-todo.md`.

Firmware layouts and stock-driver entry points:
[Linux vport commands](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/vport.c),
[firmware context layout](https://github.com/torvalds/linux/blob/v6.8/include/linux/mlx5/mlx5_ifc.h),
[DEVX command admission](https://github.com/torvalds/linux/blob/v6.8/drivers/infiniband/hw/mlx5/devx.c).

No RC ordering or recovery algorithm changed; no new TLA+ recovery claim is made.
Changes are local and uncommitted. No Git commands or public writes were used.
