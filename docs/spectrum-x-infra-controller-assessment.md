# Spectrum X requirements from infra-controller

Assessment of the local `/home/awrenn/Projects/infra-controller` source on
2026-11-02. This is a source-level dependency map, not a successful run of
NICo, DPF, Weave, or Xplane against our devices. No infra-controller files were
changed. Keep the host driver and software stock.

NICo's BF4 ASTRA path makes four-plane configuration, DPU ownership, tenant
attachments, and plane maintenance concrete integration requirements. These
should drive the model roadmap alongside reliable RoCE and GPU-memory access.
The prior generic suggestion to defer plane support should be revised for the
ASTRA milestone. We can still use the existing single segment for baseline
RDMA and packet-fault tests before adding logical planes.

## Required behavior and source evidence

| Area | What the inspected code requests | Implication for our devices |
| --- | --- | --- |
| Discovery and ownership | `ConfigureAstra` enables declared CX9 cards via Redfish `EastWestControlEnabled`, registers MAC/DPU PCI identity, and proceeds through an AC power-cycle state. Site flags gate the path. | Stable host/DPU identities, ownership transition, and reset/persistence behavior; the BMC/Redfish surface belongs in the platform integration, not the mlx5 packet codec. |
| NIC configuration | BF4 ASTRA flavor requests one VF, four planes, `Hwplb`, adaptive routing, programmable CC, RTT-response DSCP settings, and `RA2.2-runtime`. | Implement and test the observable effects of these settings, including VF isolation and plane selection. Do not merely accept their writes. |
| Stock service deployment | DPF references Weave DHCP, Weave flow controller and DOCA Xplane; it injects an externally supplied runtime profile. | Trace the stock service-to-device interfaces. NICo's source is not an implementation of the underlying proprietary algorithms or device commands. |
| Tenant attachments | The agent reconciles Weave virtual networks and PF/VF/OVS attachments, including VNI, metadata revision, readiness and stale-object deletion. | Tenant isolation and attach/detach behavior are acceptance requirements. Representors/flow steering and encapsulation requirements must be traced through stock Weave before selecting their exact device implementation. |
| Plane maintenance | Logical names resolve to DPU PF netdevs. The agent reads Xplane state, sets an explicit requested mode when needed, then reads it back; omission means observe only. | Plane withdrawal/resumption must affect forwarding and recovery, not only reported state. Preserve the distinction between desired revision and observed device state. |
| S-VPC alternative | The separate S-VPC handler uses MQTT SetVNI messages and heartbeat/version reconciliation. ASTRA uses a separate handler and Weave/Xplane path. | Do not make S-VPC MQTT firmware emulation a prerequisite for the chosen ASTRA path, or infer general DPA execution from the name `dpa_interface`. |

Implementation references in the inspected checkout:

- [Host ASTRA lifecycle](../../infra-controller/crates/machine-controller/src/handler.rs),
  `ConfigureAstra` around line 1114; `enable_astra_nic` around 2566;
  `enable_astra_all_nics` around 2711. The latter returns true when declared CX9
  cards are present and processed; do not infer a separate already-enabled
  optimization from its comment.
- [BF4 flavor](../../infra-controller/crates/dpf/src/flavor.rs),
  `bf4_astra_ew_nic_configurations` around line 820; runtime ConfigMap reference
  around 1421; xplane topology generation around 1776 and 1912.
- [ASTRA configuration delivery](../../infra-controller/crates/api-core/src/handlers/astra.rs),
  attachment construction around line 212.
- [Weave reconciliation](../../infra-controller/crates/agent/src/astra_weave.rs),
  attachment conversion around line 66 and network reconciliation around 143.
- [Plane name resolution and reporting](../../infra-controller/crates/agent/src/astra_xplane.rs),
  `resolve_netdev` around line 89 and reconciliation around 171.
- [Xplane client](../../infra-controller/crates/agent/src/xplane_client.rs),
  `reconcile` around line 73. Actual state is read every poll; Xplane does not
  store NICo's revision. The agent retries failed ports on subsequent polls.
- [Agent loop](../../infra-controller/crates/agent/src/main_loop.rs), lines
  around 1305 and 1405: maintenance-only delivery does not reconcile Weave
  attachments, and maintenance handling does not require HBN readiness.
- [ASTRA interface handler](../../infra-controller/crates/dpa-manager/src/card_handler/astra.rs)
  and [S-VPC handler](../../infra-controller/crates/dpa-manager/src/card_handler/svpc.rs).

The concrete flavor settings include `NUM_OF_PLANES_P1=4`,
`LOAD_BALANCE_MODE_P1=2`, `ROCE_ADAPTIVE_ROUTING_EN=1`,
`USER_PROGRAMMABLE_CC=1`, `ROCE_RTT_RESP_DSCP_P1=48`,
`ROCE_RTT_RESP_DSCP_MODE_P1=1`, `ROCE_CC_STEERING_EXT=2`,
`SRIOV_EN=1`, and `NUM_OF_VFS=1`. These values are source evidence for one
flavor, not a universal Spectrum-X specification. Its optimized overlay field
is `None`; this does not establish that tenant attachments need no overlay.

## Proposed implementation order

1. Select this NICo BF4 ASTRA flavor as the integration candidate and locate
   the actual `ra2.2-runtime` profile and matching stock service versions.
   The code references the profile; its contents cannot be inferred from
   the ConfigMap name. Keep the earlier Network Operator 26.7 findings as
   separate release evidence rather than silently combining those stacks.
2. Finish shared queue/memory extraction and dependable multi-WQE RC behavior.
   Investigate real GPU registration and SDK DMA access alongside this work.
3. Validate the proposed out-of-order/recovery design in TLA+ before coding it.
   Translate modeled executions and counterexamples into packet-fault tests.
4. Add a minimal four-plane configuration with one VF, stable mappings and
   a maintenance transition. During a transfer, withdraw one plane and verify
   recovery, data, completion and isolation; resume it and repeat. Keep this
   separate from any claim of hardware throughput or congestion fidelity.
5. Integrate stock ASTRA/Weave/Xplane on the separate BlueField model. Test
   provisioning, tenant attach/detach, restart and maintenance observation.
   A mock service can test NICo plumbing, but does not satisfy the stock-service
   or device-compatibility acceptance criteria.
6. Implement the selected profile's congestion/telemetry behavior after its
   exact programming interface and algorithm dependencies are known.

## Required TLA+ gate for out of order recovery

The user requires TLA+ validation if we implement out-of-order recovery.
Place the specification with the reusable RC mechanism, proposed location
`shared/mlx5/spec/rc-recovery`, and maintain a mapping to implementation state
and transitions. A finite model check is evidence for the modeled bounds,
not a proof that the Go implementation or real hardware is correct.

Model sender WQEs, outstanding packet sequence numbers, receive-window state,
DMA placements, ACK/NAK state, retries, CQ space/completion, and QP lifecycle.
Represent the network as an unordered collection capable of delay, drop,
duplication and stale delivery. Include concurrent WRITEs with overlapping
ranges, sequence-number wrap, QP/key reuse, reset, and plane withdrawal.
Use small sequence spaces and queue/window bounds to expose wrap cases.
Any epoch used for specification bookkeeping must map to a real rejection
mechanism: do not invent an on-wire generation field to make stale packets safe.

Required safety checks:

- Only valid keys/PDs/ranges and the correct live QP authorize memory access.
- Duplicate packets cannot replay a write after a later overlapping write.
- Reordering preserves RC-required visibility/ordering between WQEs.
- A successful CQE is published at most once for a signaled WQE, only after
  all required bytes and acknowledgments satisfy the completion contract.
- A stale or out-of-window ACK cannot advance completion across a hole.
- Reset, key invalidation and QP reuse cannot admit an old transfer into a
  new registration; pending DMA/completion cannot escape teardown.
- Receive bookkeeping and outstanding work remain bounded, including with
  CQ backpressure and a permanently unavailable plane.

Liveness checks need explicit assumptions. With eventual delivery and service,
retry and CQ progress must not deadlock. Finite retry limits require a separate
terminal-error property: arbitrary loss cannot guarantee success. A success
property must assume delivery before retry exhaustion (or use a separate
unbounded-retry abstraction). All-plane failure should yield the specified
error behavior, not a false successful completion.

Retain TLC configurations, bounds, tool version, results and failing traces.
Include deliberately broken variants, such as ACKing across a receive hole
or replaying a duplicate, to check that invariants catch the target failures.
Turn traces into deterministic Go tests and run the stock transfer fixture
with loss, duplication, reordering and plane-maintenance injection. No TLA+
model has been implemented or checked as part of this source investigation.
