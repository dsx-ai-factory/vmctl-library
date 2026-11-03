# CX9 GENERAL_2 and manager NIC queries, 2026-11-03

## Implemented

The ECPF now handles remote QUERY_HCA_CAP GENERAL_2 (group 0x20) for current and
maximum host PF capabilities. It uses the authenticated host observation,
including the host's advertised `hca_cap_2` support, rather than its own profile.
Disabled/absent hosts, unauthorized roles, malformed selectors and unsupported
groups retain the existing error behavior. Other remote capability groups and
capability writes remain unsupported.

The host's local GENERAL_2 response and its published observation share one
profile definition. It currently has no optional extensions, so both current
and maximum values are zero. The shared snapshot codec carries two separate
256-byte arrays, permitting tests to distinguish the paths and avoiding an
implicit assumption that future current/maximum values must agree. Snapshot
version four was 2840 bytes. The subsequent NICo S-VPC counter extension uses
version five (2936 bytes), rejecting older versions. Matching packages must
be used on both attachments. Peer authentication, nonce binding, reset
withdrawal and backpressure coalescing cover the new fields unchanged.

The ECPF also accepts explicit manager-vport (0xfffe) NIC context and NIC-state
read selectors. They return the same local NIC context, bounded UC/MC/VLAN
lists and state as the self selector. They do not alias host observations or
physical uplink state. Unknown selectors, malformed lists, host-role access,
eswitch-state modifiers and remote writes are rejected. Host and manager DMA
ownership remain separate.

## Validation

The full shared module race suite, BF3/CX9 suites, CX9 model/peer race tests
and three staging tests pass. Model tests compare host local and remote
GENERAL/GENERAL_2 responses, test distinct current/maximum observation bytes,
and reject unavailable capability groups, disabled/absent hosts and foreign
roles. Codec/peer tests preserve nonzero GENERAL_2 data through the authenticated
transport and reject old snapshot formats. Manager alias tests compare NIC
state and all list types, check bounds and reject write/role/modifier misuse.

The fresh spark4 fixture passed capability and manager-query checks using
stock Ubuntu 24.04 kernel 6.8.0-147-generic, rdma-core 50.0 and perftest
24.01.0. It compared all 4096 payload bytes for current and maximum GENERAL
and GENERAL_2 before/after host restart. All four remote queries were denied
from the host role and withdrawn while the host was absent. Explicit manager
NIC state/context/lists matched self queries. Inventory, ESW queries, MTU,
multicast and driver unbind/rebind checks also passed.

All **384 stock RDMA WRITEs** completed (64 per direction at 256, 4097 and
65536 bytes), with all six destination byte comparisons passing. ECPF VM
stop/restart revoked and restored traffic. The full fixture exited zero,
including temporary VM/network cleanup. These transfers use legacy
forwarding and host tmpfs mock-GPU buffers, not a programmed FDB or physical
GPU memory. The earlier intermittent initial connectivity failure did not
reproduce; its cause remains unresolved.

Native package: `4bfb28dc13b3fa81e573890e90584ade330ac5ece560df7063f5ca879d480734`.
Remote evidence: `/home/dt-admin/cx9-cap2/evidence/`.
Local evidence and logs: `/home/awrenn/tmp/cx9-cap2/`.
Changes remain uncommitted; no direct Git commands or public writes were used.

## Remaining work and papercuts

- Stock switchdev and management capability advertising remain disabled.
  Physical uplink state must be defined independently of manager NIC state;
  a [follow-up](connectx9-local-esw-state-report.md) adds independent manager
  ESW/uplink state and packet gates. Required context writes and fuller physical
  carrier behavior remain pending.
- Representor resource capacity and live stock devlink/OVS FDB validation
  remain pending. No DPA, ASTRA, Xplane or BF4 qualification is claimed.
- The previous `cx9-events` run's initial connectivity failure remains
  unresolved. Failure-time diagnostics now capture addresses, routes,
  neighbors and dmesg before cleanup. A subsequent pass does not resolve it.
- Fresh guests repeatedly install kernel extra modules. Existing ACCESS_REG,
  MAD_IFC/GSI and asynchronous CREATE_MKEY/cache failures remain tracked.
- GPU buffers remain host tmpfs RAM. Physical GPU registration/DMA, the future
  two RTX Pro cards, GPU selection/address translation and hardware PF/port/plane
  mapping remain open in `spectrum-x-todo.md`.
- RC sequencing/recovery and the TLA+ models are unchanged by this work.
