# CX9 port-change EQ backpressure, 2026-11-03

## Implemented

Port-change notifications (EQ event 9, DOWN subtype 1, ACTIVE subtype 4, local
port 1) no longer return an EQ-full error after an administrative state change
has already been applied. They publish immediately when space exists and retain
bounded pending state for each subscribed EQ otherwise. This covers the existing
NIC/physical-port state commands, manager ESW policy, and host HCA/policy updates
that already call the port-change notifier. Packet gates and logical state take
effect immediately; notification delivery can lag under backpressure.

Each pending EQ stores its identity, an undelivered-DOWN flag and the latest UP
flag. A DOWN cancels a stale pending UP. Recovery retains the undelivered DOWN
before UP, so a blocked EQ cannot silently lose the disruption. Repeated flaps
may coalesce into DOWN followed by the latest UP, or DOWN alone if still down.
This is bounded convergence with disruption preservation, not an ordered history
of every physical transition or a claim about silicon event coalescing.

Each EQ progresses independently. If only one slot is available, DOWN publishes
and UP remains pending. Successfully published events are not replayed merely
because another EQ is full. EQ retirement/reuse and reset discard pending work.
The existing 10 ms completion retry timer only wakes the owning frontend; it
never touches model state or guest DMA. The frontend retries publication using
the existing shared queue publisher. Actual DMA failures still return errors;
only temporary EQ capacity is deferred. Command-completion EQ backpressure and
other unrelated event paths are not changed by this work.

Removed unused `pendingPortChange`/`portWasUp` state and its dead dispatch branch.
BF3, legacy mlx5, shared module APIs, RC recovery and TLA+ models are unchanged.

## Validation

The shared module race suite, BF3/CX9 suites, CX9 model/peer race tests and
three staging tests pass. Tests exercise administrative commands with a
full EQ, independent delivery to another EQ, mask selection, event subtype and
port payload, partial recovery with one free slot, retries without duplicates,
repeated flaps starting both UP and DOWN, host grant revocation/recovery,
replacement EQ identity, reset
and retry timer lifecycle. Existing immediate port-change tests still pass.

The fresh ARM64 KVM spark4 fixture passed using stock Ubuntu 24.04 kernel
6.8.0-147-generic, rdma-core 50.0 and perftest 24.01.0. Inventory, remote
GENERAL/GENERAL_2 capabilities, manager/uplink state and ESW context queries,
NIC/list/MTU/multicast tests, host restart, and driver unbind/rebind all passed.

All **384 stock RDMA WRITEs** completed (64 per direction at 256, 4097 and
65536 bytes), with all six destination byte comparisons passing. ECPF VM
stop/restart revoked and restored traffic. The full wrapper exited zero,
including temporary VM/network cleanup. The earlier intermittent initial
connectivity failure did not recur; its cause remains unresolved. Transfers
use legacy forwarding and tmpfs mock-GPU buffers, not a live programmed FDB
or physical GPU memory.

Native package: `d5032199144a1c1aa9771383e0fab8c413b6b683ae7318529af9550c23a56f35`.
Remote evidence: `/home/dt-admin/cx9-portevents/evidence/`.
Local evidence and logs: `/home/awrenn/tmp/cx9-portevents/`.
Changes remain uncommitted. No direct Git commands or public writes were used.

## Remaining work and papercuts

- EQ saturation/recovery is model-tested. The live fixture tests ordinary stock
  notification and lifecycle behavior; it does not deliberately stall a guest EQ.
- Management capability advertising and stock switchdev remain disabled.
  Uplink NIC context, required ESW context writes with packet-path effects,
  representor resource capacity and live devlink/OVS FDB validation remain next.
- Physical forced-carrier behavior and automatic host carrier propagation from
  uplink state remain outside the current transport-backed port definition.
- The earlier intermittent initial connectivity failure remains unresolved;
  failure-time endpoint diagnostics are retained in the fixture.
- Kernel module installation cost and existing ACCESS_REG, MAD_IFC/GSI and
  asynchronous CREATE_MKEY/cache failures remain tracked.
- Mock GPU buffers remain tmpfs host RAM. Physical GPU DMA, the future RTX Pro
  cards, GPU selection/address translation, and hardware PF/port/plane mapping
  remain open in `spectrum-x-todo.md`.
- No DPA, ASTRA, Xplane or BF4 qualification is claimed.
