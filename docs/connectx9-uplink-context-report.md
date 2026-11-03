# CX9 uplink NIC context, 2026-11-03

## Implemented

The ECPF accepts QUERY_NIC_VPORT_CONTEXT (0x754), other_vport=1,
vport_number=0xffff. The bounded profile reports the local port MAC and physical
port MTU (the same model state used by PMTU), with empty UC/MC/VLAN lists.
It does not copy the manager NIC context or authenticated host observation.
GUIDs, RoCE enable, promiscuity, address filters and event subscriptions are
zero. The dedicated uplink state selector remains QUERY_VPORT_STATE op_mod=2,
self; no extra NIC-state alias or write authority was added.

Reads require an initialized ECPF and valid kernel/DEVX context. Host roles,
malformed selectors, reserved bytes, unsupported list types and unaligned list
output sizes fail. Uplink writes remain unsupported. Host absence and HCA grant
changes do not invalidate local port identity. Reset restores the existing port
profile. The implementation adds no independent cached context or new shared
library API. BF3 and legacy mlx5 remain unchanged.

This is a bounded emulator profile, not a claim of complete real CX9 firmware
context contents or PF/port/plane mapping. Stock switchdev capability advertising
remains disabled. Linux's command layout and query construction are available in
[mlx5 vport.c](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/vport.c).
The remaining representor setup and steering requirements must be checked against
[eswitch_offloads.c](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/eswitch_offloads.c)
before enabling that path.

## Validation

The model race test passes, including byte-exact zeroing of unsupported fields,
independence from deliberately different manager NIC MTU/RoCE/list state, both
kernel and valid DEVX reads, all three list selectors, host absence, invalid
requests, short/unaligned outputs, denied writes, role checks and reset.

The shared mlx5 race suite, BF3/CX9 full suites, CX9 model/peer race tests and
three staging tests pass. The fresh ARM64 KVM spark4 fixture passed with stock
Ubuntu 24.04 kernel 6.8.0-147-generic, rdma-core 50.0 and perftest 24.01.0.
The live fixture uses a custom
read-only DEVX query tool linked against stock rdma-core. It changes the manager
netdev MTU through stock ip, checks uplink MTU readback, rejects host-side uplink
reads, and compares uplink context before host disconnect and after restart.
All these checks passed, as did driver unbind/rebind and ECPF VM stop/restart.
All **384 stock RDMA WRITEs** completed (64 per direction at 256, 4097 and
65536 bytes), with all six destination byte comparisons passing. The wrapper
exited zero, including temporary VM/network cleanup. The previous intermittent
initial connectivity failure did not recur; its cause remains unresolved.

Native package: `015368d6bef22f55aec49e49a9a85b149ba37c3b834c71b51b340d02078a7ed0`.
Remote evidence: `/home/dt-admin/cx9-uplinkctx/evidence/`.
Local evidence and logs: `/home/awrenn/tmp/cx9-uplinkctx/`.

## Remaining work and papercuts

- Representor resource capacities, remaining required ESW context writes and
  stock devlink/OVS steering remain unqualified; management capabilities stay off.
- Uplink context writes, address filters, change subscriptions and a complete
  hardware GUID/identity profile are not implemented. The current MAC shares
  the model's local port identity; independently programmable physical versus
  manager-NIC MAC identity needs a hardware-backed specification before expansion.
- PMTU readback describes configured model state; physical negotiation, forced
  carrier and automatic host carrier propagation remain outside this slice.
- CVLAN effects remain model-tested. Live transfers use disabled VLAN policy,
  legacy forwarding and tmpfs mock-GPU buffers.
- The earlier intermittent initial connectivity failure remains unresolved;
  the fixture retains failure-time diagnostics. Repeated kernel-extra setup and
  ACCESS_REG, MAD_IFC/GSI and asynchronous CREATE_MKEY/cache log failures remain
  tracked in the existing reports.
- Physical GPU DMA, the future RTX Pro cards and GPU selection/address mapping
  remain open in `spectrum-x-todo.md`. No DPA/ASTRA/Xplane/BF4 qualification.

Changes remain uncommitted. No direct Git commands or public writes were used.
