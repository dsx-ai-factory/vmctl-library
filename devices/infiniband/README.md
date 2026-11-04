<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# InfiniBand device implementation and acceptance

This directory owns the design and acceptance plan for software InfiniBand (IB)
emulation. The implementation belongs to [the mlx5 component](../mlx5), and
its two-VM fixture belongs to [vmctl-examples][ib-example]. The
[user guide](../../docs/user/infiniband.md) describes preparing and running it.
The design follows the [original RShim proposal][rshim-proposal]. ARM64 and AMD64
standalone and broader workflows have passed selected guest cases with stock
drivers and OpenSM. Full qualification remains subject to the acceptance gates
below; model tests alone do not establish those claims.

The first acceptance target is two Linux VMs with modeled mlx5-compatible host
channel adapters (HCAs), an unmodified OpenSM subnet manager, and stock
`mlx5_core`, `mlx5_ib`, and rdma-core software. Applications must transfer and
validate data through the emulated HCAs without physical InfiniBand hardware.
The target is functional driver, protocol, and application testing; hardware
throughput, latency, and full adapter equivalence are outside this proposal.

## Original investigation

The preimplementation investigation used vmctl revision `47d0263b`, the existing
[mlx5 device](../mlx5/README.md), and the native device SDK. Linux v6.12 is an
initial source-layout reference, consistent with the mlx5 README. The actual
guest kernel and userspace baseline is now recorded in the
[user guide](../../docs/user/infiniband.md#recorded-validation).

### The starting mlx5 profile provided Ethernet infrastructure

The starting mlx5 model implemented PCI discovery, firmware command mailboxes,
DMA, memory keys, protection domains, doorbells, completion/event queues, and
MSI-X. Its original capability and verbs profiles selected Ethernet, and its
kernel QP path implemented registration-only queues. These paths did not supply
IB reliable-connected or unreliable-datagram traffic. The current IB additions
are described below. Opening a verbs context or registering memory is insufficient evidence
of RDMA data transfer.

Linux's [mlx5 IB driver][linux-mlx5-ib] selects its link layer and initialization
paths from firmware capabilities. An IB profile therefore needs consistent
PCI identity, capability queries, HCA/port queries, GUID/GID/P_Key tables, queue
commands, and asynchronous events. Merely changing the reported port type
does not establish compatibility with the unchanged driver or libmlx5 provider.

### InfiniBand also needs subnet management

[OpenSM][opensm] provides the subnet manager and subnet administrator that
initialize an IB subnet. Even a direct connection between two HCAs needs
management behavior: discovery, local identifier (LID) assignment, partition
configuration, and port activation. The [mlx5 MAD path][linux-mad] is a source
reference for the adapter's handling of management datagrams.

The emulator must expose a subnet management agent (SMA) and support the QP0
subnet-management and QP1 general-management traffic required by the selected
driver/OpenSM combination. Cold-start ports must advance through real
management operations; hard-coded LIDs or an unconditional `ACTIVE` result
would bypass the behavior this fixture is intended to test.

### vmctl's network attachment is Ethernet

The SDK's [PacketNetwork](../../deps/vmctl/pkg/device/network.go) carries complete Ethernet
frames. Existing bridges, TAPs, and mlx5 representors do not supply an IB fabric.
The [Peers capability](../../deps/vmctl/pkg/device/device.go) instead provides authenticated,
bounded messages between attachments of one logical device. It is a candidate
carrier for a virtual IB cable, with explicit handling for admission failure,
disconnect, and its 10 KiB message limit. Acceptance into a peer queue is not a
remote RDMA completion.

## Current implementation and acceptance status

The dedicated [mlx5-ib entrypoint](../mlx5/cmd/mlx5-ib/main.go) registers fixed
attachment ports `a` and `b`, one single-port HCA per VM, with ConnectX-5 identity
`15b3:1017` and IB PCI class `0207`. Device-owned storage persists distinct GUIDs.
The [native cable](../mlx5/ibdevice) authenticates peer membership and connection
generations; [management](../mlx5/ib/management) and
[transport](../mlx5/ib/transport) implement the bounded direct-link profile.
The [model integration](../mlx5/model/infiniband.go) connects firmware commands,
queues, DMA, and completion/event delivery to those packages. Ethernet remains
a separate profile.

The XRC capability bit is retained for the stock driver's reserved XRCD handles;
XRC data QPs are explicitly unsupported. Default shared-receive resources serve
the kernel's initialization path, without application SRQ data support. Neither
probe-time resource should be read as a broader verbs compatibility claim.

The upstream compatibility extension adds unicast global address handles and
UD GRH delivery, UC SEND/WRITE, standard eight-byte RC atomics, extended-CQ
ignore-overrun handling, and queue/read-depth limits sufficient for the pinned
upstream verbs fixtures. Each operation is implemented in the device and has
model/transport regressions. The example's `upstream/` workflow runs unchanged,
pinned Pyverbs, perftest, and Google RDMA tests and retains individual outcomes.
Its current execution evidence must be read separately from the historical
RC/UD-only results below; those older runs do not qualify newly added behavior.

The ARM64 and AMD64 standalone runs passed on 2026-10-30. Each passed all 36
reported checks: stock-driver discovery, OpenSM activation, 20 content-checked
RC ping-pong runs, 28 paired libibverbs scenarios, local and peer PMA queries,
and endpoint restart with stable GUIDs and fresh transfers. Cleanup removed
both fixture VMs and their stack in each run. Full module tests, vet, race
checks, and 17 harness regressions also passed on both Linux architectures.
Those historical smoke results are supplemented by full broader AMD64 and ARM64
runs on 2026-10-30: each passed all 253 reported checks and cleanup, with
independent evidence verification. They qualified selected resource, fault-injection,
independent-fabric isolation, admitted in-flight peer-loss/recovery, and native
mlx5 Ethernet coexistence cases. The final standalone rerun on each architecture
also passed 36 checks on its corresponding device/probe/image; 80 host-safe
regressions and full module, race, and vet checks passed on both architectures.
The ARM64 broader and standalone runs used the exact same source snapshot,
required no implementation changes, and preserved the 14 pre-existing host VMs.
Guest testing verified fixes for the
stock kernel's UID-zero `QUERY_QP`, CQ-error event layout, and QP exhaustion
status. See the [AMD64](../../docs/user/infiniband.md#broader-amd64-qualification-2026-10-30)
and [ARM64](../../docs/user/infiniband.md#broader-arm64-qualification-2026-10-30)
broader validation records for exact results and source/report/image identities.
These historical runs covered selected cases rather than complete IB-01 through
IB-08 qualification. They did not qualify RShim coexistence, PCI function reset,
or driver unbind/rebind. The
[current upstream compatibility record](../../docs/user/infiniband.md#upstream-compatibility-extension-2026-11-04)
separately tracks the expanded profile and driver recovery.

## Required scope and boundaries

### Adapter and fabric architecture

Start with one isolated logical device representing a two-ended virtual cable
on one vmctl daemon. Each of its two fixed attachments exposes one single-port HCA PF
to a different VM. Give each HCA distinct, stable node and port GUIDs and its
own queues, memory keys, protection domains, and DMA capability. Shared cable
membership must not imply shared adapter identity or guest-memory authority.

Provide a dedicated IB device entrypoint/profile and reuse the common mlx5
command, DMA, and queue machinery where its semantics match. Keep the IB
transport and management implementation explicit, and retain regression
coverage for the existing Ethernet profile. Choose the PCI generation and
hardware descriptor together: [native registration](../../deps/vmctl/pkg/device/native/native.go)
requires metadata and runtime hardware to agree. Final source placement and
shared-package extraction belong to the first implementation design.

```mermaid
flowchart LR
    A["VM A: application / libibverbs / libmlx5"] --> KA["mlx5_core + mlx5_ib"]
    KA --> HA["Emulated HCA A: PCI / queues / DMA / SMA"]
    HA <-->|"IB packets over authenticated device peers"| HB["Emulated HCA B: PCI / queues / DMA / SMA"]
    HB --> KB["mlx5_core + mlx5_ib"]
    KB --> B["VM B: application / libibverbs / libmlx5"]
    SM["OpenSM in VM A"] -->|"ib_umad / management QPs"| KA
```

Carry the supported IB packet headers and payloads in a versioned internal
envelope, including endpoint identity and connection generation. Validate LIDs,
QP numbers, partition keys, lengths, and packet sequence numbers at the receiver.
Segment RC messages at the negotiated IB MTU; each UD datagram must fit its
supported MTU without segmentation. Each packet plus envelope must fit the peer
limit. Bound outstanding packets, retries, reassembly, and queued bytes.
Reserve progress for management traffic under data load. A reliable underlying
socket must not replace IB acknowledgements, retries, or duplicate suppression.

All guest-memory access must use the owning function's SDK DMA capability from
frontend callbacks. Peer workers and timers enqueue bounded work and notify the
frontend; they cannot access guest memory directly. The destination HCA validates
the remote key, protection domain, permissions, and range before copying data.
Memory contents must be visible before the corresponding successful completion.
Preserve DMA errors, including possible partial transfers, instead of completing
failed work successfully.

Persist endpoint identity and configuration through device-owned storage.
Queues, registrations, retry state, and in-flight transfers are volatile.
Reset or reconnection must invalidate old resources and reject stale traffic;
it must not replay an earlier transfer into a newly registered buffer.
Application recovery creates fresh resources after the affected QPs fail.

This initial topology uses existing device bindings and adds no stack YAML
fields. Multi-node switches, dynamic fabric membership, and cross-host fabric
qualification need separate designs. Any required SDK extension must be reviewed
before implementation. A stack schema change requires the repository author's
explicit approval of the exact shape and compatibility behavior under
[repository guidance](../../deps/vmctl/AGENTS.md#stack-yaml-schema).

### Initial compatibility contract

The first complete milestone should cover:

- Stock-driver discovery and truthful capabilities, including enforced limits
  for ports, QPs, CQs, memory registrations, scatter/gather entries, and MTU.
- OpenSM discovery and activation of the direct-connected pair: required
  directed-route/LID-routed management requests, NodeInfo/NodeDescription,
  PortInfo, GUID/P_Key tables, and port-change events. Implement the firmware
  MAD/HCA-vport commands exercised by the pinned driver, with explicit errors
  for unsupported methods and attributes.
- Protection domains, registered guest memory, local/remote key validation,
  queue creation/destruction, and legal QP transitions from RESET through INIT,
  RTR, and RTS, plus error/reset handling. The initial memory model uses pinned
  guest CPU-memory buffers; [MR access flags][reg-mr] control access.
- Reliable Connected (RC) SEND/RECV, RDMA READ, and RDMA WRITE; Unreliable
  Datagram (UD) unicast SEND/RECV and address handles. Implement the required
  [work-request semantics][post-send], scatter/gather, negotiated inline data,
  signaled/unsignaled work, and both polled and event-driven completions.
- RC packet sequencing, acknowledgements, bounded retries, receive-not-ready
  (RNR) handling, timeout/error completions, and flush behavior. UD must retain
  datagram loss semantics. Neither transport may report unperformed work as
  successfully received by the peer.
- P_Key membership enforcement, UD Q_Key checks, per-HCA resource ownership,
  bounded backpressure, basic traffic/error counters, and structured diagnostics
  identifying the endpoint, QP, operation, and underlying failure.

IP over InfiniBand (IPoIB) and RDMA connection management are the next milestone.
They add multicast membership/forwarding, the subnet-administrator records needed
for address/path resolution, kernel `ib_ipoib`, and connection/rejection/
disconnect handling. The first RC tests can exchange QP metadata over management
Ethernet without these features. That bootstrap does not make the data transport
RoCE or establish RDMA-CM compatibility.

The current profile excludes RoCE, SR-IOV/SFs, dual-port/VPI switching, XRC/DC
transports, application shared receive queues, memory windows, on-demand paging,
GPUDirect RDMA, GPU/NCCL qualification, physical-fabric interoperability,
live migration, and physical link/congestion/performance modeling. Advertise
only implemented capabilities. If the pinned stock driver's initialization
requires a deferred resource, implement its required subset explicitly or revise
the milestone; do not satisfy probing with fabricated success. RShim remains
available for separate DPU provisioning workflows but is not an IB prerequisite.

## Implementation sequence

1. **Freeze the compatibility profile.** Select the mlx5-compatible PCI
   generation, guest architecture, kernel, rdma-core/libmlx5, OpenSM, and perftest
   versions. Record image digests and capture initialization/management commands.
   Inventory required firmware commands and WQE/CQE layouts against the selected
   sources. Resolve the shared-code and two-attachment package layout.
2. **Bring up the HCA frontend.** Implement identity, IB capability/port queries,
   resource ownership, and interrupts. Verify unmodified drivers bind and expose
   real verbs and management interfaces. Keep absent fabric state observable.
3. **Bring up the virtual cable and subnet.** Add packet framing, SMA/MAD support,
   management queues, and port events. Let stock OpenSM discover both endpoints,
   assign addressing, and activate the ports. Test disconnect/reconnect before
   adding application traffic.
4. **Implement and qualify verbs.** Add registration and RC/UD data paths, remote
   access checks, completions, ordering, retries, and error behavior. Run the
   initial acceptance gates below with integrity checks and fault injection.
5. **Add IPoIB and RDMA CM.** Qualify multicast, address/path resolution, stock
   IPoIB networking, and `rping`, independently of the direct-verbs milestone.
6. **Add application profiles.** Pin selected UCX/MPI and Kubernetes RDMA
   workflows, then extend capabilities only as those workflows require.
   SR-IOV isolation and multi-node fabric/switch management have separate gates.

## Testing use cases and success criteria

These are complete qualification gates, broader than the executable standalone
smoke workflow. Its recorded results cover only the cases it actually exercises;
they do not establish completion of every gate. Initial support requires gates
IB-01 through IB-08; later gates expand the compatibility claim independently.
Every run must distinguish passed, failed, skipped, and blocked prerequisites.

| Gate / use case | Required evidence |
|---|---|
| IB-01: driver discovery | Two unmodified guest driver/provider stacks bind; `ibv_devinfo` reports `InfiniBand`; real sysfs, uverbs, and umad interfaces exist; GUIDs are distinct and stable across VM restart; reported limits match enforcement. |
| IB-02: subnet bring-up | With no SM on a fresh subnet, ports do not claim configured ACTIVE state. Stock OpenSM discovers both HCAs and assigns usable LIDs/P_Keys before activation. Port queries and SM logs agree. Link reconnect and SM resweep recover without editing guest status. |
| IB-03: RC and UD messaging | Content-validated RC ping-pong and a UD probe pass bidirectionally, using polling and completion events. Exercise zero-length and boundary-size messages where supported, packet/page crossings, multiple SGEs, queue wrap, and concurrent QPs. UD loss must not appear as successful remote receipt. |
| IB-04: remote memory | A verbs probe verifies complete buffers after RDMA READ/WRITE, ordering, unaligned/page-crossing accesses, and completion status. `ib_read_bw`/`ib_write_bw` add stock-tool smoke coverage; bandwidth output alone is not integrity evidence. |
| IB-05: protection and isolation | Invalid/stale lkeys/rkeys, wrong PDs, missing access permissions, overflowing/out-of-range addresses, incompatible P_Keys, and wrong UD Q_Keys are rejected with appropriate errors/drops. Unauthorized memory remains unchanged and independent QPs continue. Two fabrics deliberately reusing LIDs/QPNs cannot exchange data or management requests. Sequential cross-fabric attempts with live INIT guards must increase only local rejection counters; direct sysfs samples must show unchanged foreign accepted-packet/data and rejection counters, unchanged guard buffers/CQs, distinct local peer GUIDs, and successful recovery on both fabrics. Queries must not generate counted traffic; reset, saturation, or continuing baseline drift invalidates the proof. |
| IB-06: loss and resource limits | Inject packet loss, duplicates, malformed/out-of-order packets, full queues, CQ exhaustion, missing receives, and retry exhaustion. Distinguish ACK retry exhaustion against an allocated INIT guard or dropped requests (`IBV_WC_RETRY_EXC_ERR`, 12), missing-receive RNR exhaustion (13), and submissions after explicit peer QP RESET/lifetime retirement (`IBV_WC_WR_FLUSH_ERR`, 5). For the RESET case, verify successful RC traffic first, then observe the sender's ERROR state before posting the work expected to flush; in-flight peer loss has a separate test. Verify the guarded QP state and unchanged buffers, then recover with fresh QPs. Check bounded resource use, no duplicate application delivery, and appropriate completion or asynchronous errors (including CQ overrun). Invalid QP transitions and unsupported commands fail explicitly. |
| IB-07: lifecycle and cleanup | Kill the verbs process, reset an HCA, reboot a VM, and disconnect/reconnect a peer during transfers. Old keys/packets cannot affect new resources; GUIDs persist; resource counts return to baseline; subsequent transfers pass. Restarting one fabric leaves another operational. |
| IB-08: coexistence | Run the existing mlx5 Ethernet regression/standalone workflows after common-code changes. Where a combined DPU fixture is used, retain its RShim provisioning/console checks. IB failures must not corrupt unrelated Ethernet or RShim devices. |
| IB-09: IPoIB and RDMA CM (later) | Stock `ib_ipoib` passes multicast join/leave, ARP/neighbor resolution, and IPv4/IPv6 integrity checks. `rping -V` validates transfers over IPoIB addresses; failed route/connection requests and disconnects produce the expected CM events. |
| IB-10: application integration (later) | A pinned CPU-buffer UCX/MPI workload verifies message/reduction results and proves use of the emulated IB device. A pinned Kubernetes RDMA plugin workflow discovers/allocates the device, performs pod-to-pod verbs transfers, and cleans up on pod restart. TCP fallback or device enumeration alone cannot pass these gates. |
| IB-11: virtual functions and larger fabrics (later) | Stock PF/VF drivers and selected Kubernetes SR-IOV workflows verify VF creation, GUID/P_Key policy, allocation, teardown, and isolation. A separate switch model passes discovery/routing and multi-node fault tests before larger-fabric support is claimed. |

Stopping OpenSM on an already configured subnet does not necessarily stop
existing traffic. Test cold-start dependence on the SM separately from SM
restart/resweep and from actual link loss; do not invent an SM-liveness-based
data-path failure.

### Guest smoke test

The [standalone fixture][ib-example] provides two HCA guests and separate
management Ethernet. Its harness starts one OpenSM instance bound to the chosen
port and waits for both IB ports to become ACTIVE. The following commands show
the stock-tool checks inside a running pair; use the [user guide](../../docs/user/infiniband.md)
to build and launch the complete workflow. Discover actual device names;
`mlx5_0` below is an example.

```sh
# Both guests: verify the selected device and link layer.
ibv_devinfo -d mlx5_0

# Server guest.
ibv_rc_pingpong -d mlx5_0 -i 1 -c -s 4096 -n 1000

# Client guest: replace the address with the server's management IP.
ibv_rc_pingpong -d mlx5_0 -i 1 -c -s 4096 -n 1000 <server-management-ip>
```

The stock [RC ping-pong tool][rc-pingpong] uses TCP for initial endpoint exchange;
its payload travels through the selected RC QPs. `-c` enables buffer checking.
Repeat with `-e` on both sides for completion events and with supported sizes
around MTU/page boundaries. The acceptance harness must enforce deadlines,
check both exit statuses and expected transfer counts, and retain both logs.

After IB-09, use [rping][rping] with `-V` and bounded message counts over the
guests' IPoIB addresses. Keep [perftest][perftest] RDMA-CM mode (`-R`) behind that
gate. The pinned perftest runs provide completion and throughput smoke coverage;
they do not validate complete buffer contents. Use the content-validating verbs
probe for READ/WRITE integrity acceptance, and verify dependencies and assertions
before enabling test modes from a different perftest version.

### Validation and evidence

Add model tests for wire layouts, state transitions, resource ownership, DMA
bounds, key reuse, retries, and completion ordering; use deterministic fault
injection and fuzz malformed command/packet inputs. Native frontend tests cover
callback/DMA rules and interrupts. These support, but do not replace, stock
guest-driver acceptance.

Keep core IB fixtures with their device or integration owner, following
[core device acceptance](../../deps/vmctl/integration/tests/devices/README.md). The existing
`devices` acceptance case tests the simple device and does not validate IB.
DPF/NICo application labs now live in [vmctl-examples][examples]; select and pin
their actual workflows before claiming related integration coverage.

Follow the [VM testing rules](../../deps/vmctl/AGENTS.md#vm-operations) for checkout-dependent
work: use the disposable nested-KVM development environment, verify matching
client/daemon and KVM readiness, invoke `vm` through PATH, and remove every
created VM/device on success or failure. Pin guest images and dependencies;
keep image build contexts self-contained and reuse valid build caches.

For each gate, retain vmctl/device revisions, image digests, host/guest
architectures, kernel/module and tool versions, topology, GUID/LID/P_Key state,
selected capabilities, exact commands, deadlines, exit codes, kernel/SM/device
logs, payload checks, and cleanup inventories. Record reports per test and retain
failed runs. Functional results apply to the tested profile; emulator timings
do not qualify physical hardware performance.

## Remaining acceptance decisions

- Does the selected ConnectX-5 profile pass the full contract with the recorded
  Linux/rdma-core/OpenSM combination on both supported guest architectures?
- Do the exposed management attributes, MTUs, resource quotas, timeout policy,
  and counters match enforcement under real driver and application workloads?
- Does the two-ended peer transport maintain management progress and retry
  behavior under the full guest loss, resource-limit, and lifecycle tests?
- Which named UCX/MPI, Kubernetes, or DPU workflow should drive the next
  milestone after standalone verbs and IPoIB/CM acceptance?

The original investigation reviewed source and documentation only. The current
implementation and recorded guest evidence are described above. Keep unrun or
failed gates distinct from passed checks; model tests alone do not qualify stock
guest compatibility.

[rshim-proposal]: https://github.com/NVIDIA-dev/vmctl/pull/268/changes
[linux-mlx5-ib]: https://github.com/torvalds/linux/blob/v6.12/drivers/infiniband/hw/mlx5/main.c
[linux-mad]: https://github.com/torvalds/linux/blob/v6.12/drivers/infiniband/hw/mlx5/mad.c
[opensm]: https://github.com/linux-rdma/opensm
[reg-mr]: https://github.com/linux-rdma/rdma-core/blob/master/libibverbs/man/ibv_reg_mr.3
[post-send]: https://github.com/linux-rdma/rdma-core/blob/master/libibverbs/man/ibv_post_send.3
[rc-pingpong]: https://github.com/linux-rdma/rdma-core/blob/master/libibverbs/man/ibv_rc_pingpong.1
[rping]: https://github.com/linux-rdma/rdma-core/blob/master/librdmacm/man/rping.1
[perftest]: https://github.com/linux-rdma/perftest/blob/master/README
[examples]: https://github.com/NVIDIA-dev/vmctl-examples
[ib-example]: https://github.com/NVIDIA-dev/vmctl-examples/tree/main/examples/infiniband
