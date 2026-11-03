# CX9 manager and uplink administrative state, 2026-11-03

## Implemented

The ECPF supports QUERY/MODIFY_VPORT_STATE for its own ESW vport (op_mod 1,
self zero or explicit other_vport 0xfffe) and the local uplink (op_mod 2,
self zero). These follow the stock Linux selector used by
[mlx5_eswitch_set_vport_state](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/eswitch.c).
Both expose DOWN, UP and AUTO independently of host HCA enable and host vport
administrative policy. Writes require kernel UID zero. DEVX reads require a
valid user context. Invalid states, reserved bytes, foreign roles, short
responses and inconsistent selectors are rejected.

Manager ESW DOWN blocks manager-originated packets and delivery into its
receive queues, changes its logical NIC state, and uses the existing port-change
notification path. Host/uplink forwarding continues. Uplink DOWN blocks ingress
from and delivery to the external segment while preserving host/manager internal
forwarding and manager receive DMA. Both gates apply to programmed model FDB
paths; the uplink gate also applies to legacy host/uplink forwarding. Resource
reset returns both policies to AUTO. The former broad requirement that both
links exist before any FDB forwarding is removed; each source/destination now
checks its own availability.

Uplink operational state means an attached native Ethernet transport, physical
port administrative state UP, and uplink policy not DOWN. It does not depend on
host HCA grant or manager NIC administrative state. This is a transport-backed
simulation: it does not measure physical PHY negotiation, cable health or peer
reachability. UP and AUTO currently use the same availability condition.
Uplink policy does not synthesize host carrier changes or bypass host resource
ownership. The host control protocol is unchanged.

## Validation

The shared module race suite, BF3/CX9 suites, CX9 model/peer race tests and three
staging tests pass. New tests exercise all policy states and selectors, kernel
write versus DEVX read authority, reset and invalid inputs. FDB tests verify
manager DOWN isolation, uplink DOWN isolation, blocked manager receive DMA,
internal host/manager DMA while the uplink is DOWN, and forwarding restoration.
Tests also check that host grant and manager NIC state do not alter uplink state,
while physical port admin state and missing transport do.

The fresh ARM64 KVM spark4 fixture passed using stock Ubuntu 24.04 kernel
6.8.0-147-generic, rdma-core 50.0 and perftest 24.01.0. Read-only DEVX queries
reported AUTO/UP for manager self, explicit manager and local uplink, before
and after host restart. All three selectors were denied from the host role.
Existing inventory, ESW context, GENERAL/GENERAL_2, NIC/list/MTU/multicast and
host restart checks passed, as did driver unbind/rebind.

All **384 stock RDMA WRITEs** completed (64 per direction at 256, 4097 and
65536 bytes), with all six destination buffer comparisons passing. ECPF VM
stop/restart revoked and restored traffic. The full wrapper exited zero,
including temporary VM/network cleanup. The earlier intermittent initial
connectivity failure did not recur and remains unresolved. Transfers use the
legacy forwarding path and tmpfs mock-GPU buffers, not a live programmed FDB
or physical GPU memory.

Native package: `1a231b2de62038148ec5be3681041dbd89f2feb0e445d2dd4bbc2b590dad033f`.
Remote evidence: `/home/dt-admin/cx9-localstate/evidence/`.
Local evidence and logs: `/home/awrenn/tmp/cx9-localstate/`.
Changes remain uncommitted; no direct Git commands or public writes were used.

## Remaining work and papercuts

- Stock switchdev and management capability advertising remain disabled.
  State writes and their FDB effects are model-tested; stock DEVX admits reads
  but not MODIFY_VPORT_STATE through its general command path. No filter bypass
  is used. Live devlink/OVS writes await the full supported eswitch profile.
- Uplink NIC-context behavior, required ESW context writes with actual packet
  effects, and representor capacities remain pending before stock discovery.
- Physical forced-carrier behavior and automatic host carrier propagation from
  uplink state are not modeled. The attachment-only link definition must not be
  mistaken for physical SPX9 qualification.
- The [port-event follow-up](connectx9-port-event-retry-report.md) adds bounded
  full-EQ retry and preserves an undelivered DOWN before recovery. Saturation
  is model-tested; the ordinary live fixture does not force EQ exhaustion.
- The earlier intermittent initial connectivity failure remains unresolved;
  failure-time endpoint diagnostics are enabled in the fixture.
- Kernel extra-module setup cost and existing ACCESS_REG, MAD_IFC/GSI and
  asynchronous CREATE_MKEY/cache failures remain tracked.
- Transfers still use tmpfs host RAM as mock GPU memory. Physical GPU DMA,
  the future RTX Pro cards, GPU selection/address translation and physical
  PF/port/plane topology remain open in `spectrum-x-todo.md`.
- No DPA, ASTRA, Xplane or BF4 qualification, and no new RC/TLA+ claim.
