# CX9 eswitch discovery prerequisites, 2026-11-02

## Implemented

Host HCA grant changes now generate ESW_FUNCTIONS_CHANGED (EQ event 0x0e) on
subscribed ECPF event queues. ENABLE_HCA/DISABLE_HCA updates the same policy
reported by QUERY_ESW_FUNCTIONS before queuing the notification. Repeating the
same policy does not notify. Vport administrative state, link state and peer
presence do not change this inventory: its disabled bit reports the manager's
HCA grant, not host driver/VM liveness. VF counts remain zero.

Notifications are coalesced hints to re-query current inventory, not an ordered
history of every transition. Pending delivery is tracked per subscribed EQ
identity; a full EQ retries without duplicating an event on an EQ that already
accepted it. Retired/replaced EQs discard pending work. Reset clears it.
The retry timer only wakes the manager's owning frontend, which performs all
DMA and publication. No host DMA or cross-function resource access is added.

The existing NIC vport-change event now uses the same model-local bounded EQ
publication helper. Its subscription selection and one-shot arming are unchanged.
BF3, legacy mlx5 and the shared protocol library are unchanged by this slice.

QUERY_ESW_VPORT_CONTEXT (0x752) now supports ECPF self, explicit manager 0xfffe,
host PF zero and uplink 0xffff selectors. Responses describe the actual default
context: no VLAN rewriting, metadata pass-through or software steering ICM
addresses. These are manager-owned profile properties and remain readable while
the host is absent, unlike observed host NIC context/capabilities. Unknown
vports, reserved fields, host-role queries and inactive managers are rejected.
Valid DEVX contexts can read; MODIFY_ESW_VPORT_CONTEXT remains rejected because
its packet-path behaviors are not yet implemented. No settings are accepted
without their effects.

Stock-driver references: Linux 6.8
[eswitch notification registration and inventory queries](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/eswitch.c)
and [ESW context wire layouts](https://github.com/torvalds/linux/blob/v6.8/include/linux/mlx5/mlx5_ifc.h).

## Validation

The full shared module race suite, BF3 and CX9 suites, CX9 model/peer race suites
and three staging tests pass. Model tests issue host enable/disable firmware
commands, compare inventory, and verify notification type, zero payload,
interrupt, coalescing, independent EQ backpressure, mask selection, retirement,
reset and role restrictions. Existing NIC event tests pass after sharing the
publication helper. ESW query tests cover all supported selectors, kernel/DEVX
read access, command bounds and rejection of unsupported writes.

The first fresh spark4 run passed ESW context and existing vport/capability
queries, including host restart, but failed the subsequent initial five-ping
connectivity check (zero replies). The wrapper cleaned up the guests before
endpoint state could be inspected. This is not a passing transfer run and its
cause is not established. Evidence is preserved under
`/home/dt-admin/cx9-events/evidence-initial-ping-failure/`.

The wrapper now collects bounded per-guest address, route, neighbor and dmesg
snapshots on failure before cleanup. A fresh rerun with the **same native device
package** passed the complete fixture on stock Ubuntu 24.04 kernel
6.8.0-147-generic, rdma-core 50.0 and perftest 24.01.0. No ping retry or device
change was introduced to make that rerun pass. The initial failure remains an
unresolved intermittent connectivity issue, not a fixed or dismissed defect.

Live read-only DEVX checks passed for ECPF self/manager/host/uplink ESW contexts,
nonexistent-VF rejection and denial from the host role. ECPF context queries
were rechecked after host restart. Existing inventory, local/remote NIC state/lists, capabilities, MTU,
multicast and policy queries passed. All **384 stock RDMA WRITEs** completed:
64 per direction at 256, 4097 and 65536 bytes, with six destination byte
comparisons passing. Driver unbind/rebind and ECPF VM stop/restart revoked and
restored traffic. The full rerun exited zero, including temporary VM/network
cleanup. Transfers use legacy forwarding and tmpfs mock-GPU memory; no live FDB
or physical GPU validation is claimed.

Both runs used native package:
`7c55ac530f64451c589107ff6b13a748b06963d26a12c9005425d8773718f1ea`.
Passing evidence: `/home/dt-admin/cx9-events/evidence/`.
Both evidence directories and test/runner logs are copied under
`/home/awrenn/tmp/cx9-events/`.
Changes remain local and uncommitted. No direct Git commands or public writes
were performed.

## Remaining work and papercuts

- Stock switchdev and ESW_FUNCTIONS_CHANGED capability advertising remain
  disabled. Event DMA is model-tested; the live fixture does not claim to run
  the stock eswitch event handler or discover representors.
- Finish required manager/uplink NIC/state selectors, ESW context writes with
  actual packet effects, and representor queue/table capacity before enabling
  supported eswitch capabilities. Then validate stock devlink and OVS
  allow/drop/restore with RDMA through a programmed FDB.
- The existing general profile advertises `hca_cap_2`. Linux 6.8's
  `mlx5_esw_vport_caps_get` asks for remote GENERAL_2 after GENERAL when
  `vhca_resource_manager` is enabled. The [GENERAL_2 follow-up](connectx9-general2-manager-report.md) now supplies
  authenticated observations. Management advertising remains disabled.
- CVLAN insertion/stripping, metadata pass-through, trust/spoof checking,
  rate control and software steering ICM addresses remain unsupported.
- Repeated kernel-extra-module installation makes fresh guest tests slow.
  Expected vsock failures during reboot are retried by the fixture.
- Existing ACCESS_REG, MAD_IFC/GSI and asynchronous CREATE_MKEY/cache driver
  failures remain tracked; successful RC traffic does not qualify those paths.
- Mock-GPU buffers remain tmpfs host RAM. Real GPU registration/DMA, the future
  RTX Pro cards, GPU selection/address translation and actual SPX9 hardware
  PF/port/plane mapping remain open in `spectrum-x-todo.md`.
- No DPA, ASTRA, Xplane or BF4 qualification, and no new RC/TLA+ claim.
