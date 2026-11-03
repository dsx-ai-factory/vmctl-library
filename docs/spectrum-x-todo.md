# Spectrum X SuperNIC development TODO

## Agreed scope

Build a preliminary ConnectX-9-oriented SuperNIC device for two hosts on one
Ethernet segment. Each host attaches directly to its own NIC. The first
milestone is an RDMA WRITE using unmodified host NIC drivers and RDMA software.
BlueField ASTRA control and DPA use cases follow the basic transfer example.

Use two new device models, `devices/bf3` and `devices/connectx9`, backed by
`shared/mlx5` libraries. Keep `devices/mlx5` independent and unchanged; harvest
code from it without making it a consumer. The mock GPU never imports the
shared mlx5 library. Expand BF3 to BF4 later for the ASTRA work.

The user approved a temporary shortcut for mock GPU memory on 2026-11-02.
Start with simulated GPU data backed by registered host RAM; keep the NIC
driver and RDMA provider stock. Record exactly how data is populated and
verified. This milestone does not establish CUDA or GPUDirect compatibility.
Later, attach the two RTX Pro GPUs on the development host and replace the
shortcut with real GPU memory and stock GPU software.

## Current status

- [x] Locate Core: `/home/awrenn/Projects/vmctl`.
- [x] Locate Library: `/home/awrenn/Projects/vmctl-library`.
- [x] Inspect existing mlx5 and mock NVIDIA GPU implementations.
- [x] Confirm installed host client and daemon both use `/usr/local/bin/vm`.
- [x] Agree that simulated GPU memory is acceptable for the initial milestone.
- [x] Run the initial two-node host-RAM surrogate example: six verified
  transfers, 256/4097/65536 bytes in both directions. See the
  [ConnectX-9 report](connectx9-validation-report.md) for scope and gaps.

The existing mlx5 device is an Ethernet implementation with RoCE disabled.
The existing `nvidia_gpu` device provides identity and fabric state, but no
data memory or compute; its guest driver and NVML implementation are mocks.
Both limitations require implementation work, not just a stack configuration.

## BF3 and shared library foundation

- [x] Create independent BF3 source and tests harvested from mlx5.
- [x] Extract mlx5 layouts and field codecs into `shared/mlx5/protocol`.
- [x] Make BF3 use the shared codec while retaining its own policy and state.
- [x] Add staging that includes shared sources in the device build module.
- [x] Build the BF3 option ROM and pass BF3 native and model tests.
- [x] Validate stock-driver BF3 Ethernet forwarding with `dmfs`: 60/60
  regular/jumbo pings passed; fixture cleanup verified. See
  [validation report](bf3-validation-report.md) for evidence and papercuts.
- [ ] Implement missing HWS namespace/STC initialization before qualifying
  default hardware steering on Linux 7.0.
- [ ] Cover rejected initialization probes and qualify the RDMA driver.
- [ ] Make live test package inputs reproducible without per-run apt downloads.
- [x] Extract shared command, memory, queue, Ethernet/RSS and instrumentation
  mechanisms; see [cleanup report](shared-mlx5-cleanup-report.md).

## First milestone implementation and qualification

The bounded IPv4 WRITE example passes. The checklist below retains broader
requirements that are not yet fully qualified; see the validation report.


- [x] Define a separate SuperNIC device entrypoint, reusing mlx5 mechanisms
  where appropriate. Establish stock driver/version and PCI identity support;
  do not equate a changed PCI ID with ConnectX-9 compatibility.
- [x] Support direct host NIC attachment to the managed Ethernet segment
  without requiring a DPU VM for forwarding.
- [ ] Implement the required stock mlx5 RoCE initialization and capability
  negotiation, advertising only implemented features.
- [ ] Implement memory registration, protection domains, local/remote key and
  access validation, and address translation for registered host buffers.
- [x] Implement the bounded reliable-connected queue-pair setup, RDMA WRITE work requests,
  RoCEv2 packet exchange, remote DMA writes, and completion reporting.
- [ ] Define and test packet sequencing, acknowledgments, retry/error behavior,
  MTU segmentation, and resource teardown needed by the chosen stock workload.
- [ ] Add deterministic mock GPU data population and destination inspection.
  Document the memory shortcut and keep it out of the NIC driver/provider.
- [x] Add a two-host stack with one SuperNIC per host and one Ethernet segment,
  using existing stack schema fields.
- [x] Run stock RDMA software in both guests; record OS, kernel, driver,
  provider, tool versions, and exact invocations.
- [x] Verify destination bytes as well as successful completions. Exercise
  multiple sizes, including transfers larger than the path MTU, in both
  directions. Add negative tests for invalid keys and out-of-range writes.
- [x] Retain reproducible build/run/cleanup instructions and local test
  evidence. Remove test VMs on both success and failure.

## Open question: GPU selection and DMA reads

- [ ] How does the Spectrum/ConnectX-9 device select a GPU and perform the
  source DMA read (the user's “A read”)? Trace the application-selected GPU
  allocation through memory registration, lkey/rkey, work request, and NIC
  address translation. Identify who owns GPU selection and how the NIC DMA
  path reaches that allocation.
- [ ] What must change when moving from mock GPU memory to the two real RTX
  Pro GPUs? Validate DMA-BUF/peer-memory registration, PCIe/IOMMU reachability,
  buffer lifetime, GPU/NIC synchronization, and vmctl DMA mapping support.
  Host-RAM-backed transfers alone do not answer this or prove GPUDirect works.
  Preserve the stock host driver/provider requirement and document any model
  or device SDK changes before claiming real GPU compatibility.

## Replace the mock memory shortcut

- [ ] Inventory the two local RTX Pro GPUs and establish their exact models,
  GPUDirect support, IOMMU groups, and supported vmctl attachment path.
- [ ] Attach one physical GPU to each test host when the user is ready.
- [ ] Use stock NVIDIA GPU drivers and CUDA to allocate and populate buffers.
- [ ] Register actual GPU memory through a supported DMA-BUF or peer-memory
  path and validate NIC access to it; identify any missing vmctl/device DMA
  support rather than silently staging through host RAM.
- [ ] Repeat the RDMA WRITE with source and destination in real GPU memory,
  verifying content and synchronization with stock software.
- [ ] Remove the temporary memory shortcut from that acceptance run and
  document any remaining emulation boundaries.

## Later milestones

- [ ] Explore DPA execution after the basic RDMA path passes.
- [ ] Define BlueField ASTRA ownership and control of the SuperNIC, including
  provisioning, reset, access isolation, and recovery.
- [ ] Extend tests to ASTRA-managed transfers and selected DPA use cases.

Keep work and evidence local. Public writes and Git operations require the
specific authorization described in the user's repository instructions.

## Model cleanup after the first transfers

- [x] Prune inactive BF3 control/HWS/hairpin internals from ConnectX-9 and
  extract focused command, memory, queue and packet mechanisms.
- [ ] Resolve IPv6 capability mismatch, unsupported probes, QP resource pinning,
  and full query/error/flush semantics before widening compatibility claims.
- [x] Add bounded loss/retry, queue-wrap and CQ-backpressure tests.
- [ ] Qualify long-duration sustained traffic beyond the current acceptance runs.
- [ ] Pin live-test inputs, resolve perftest payload parsing, and improve
  fixture readiness and interface discovery.

## Spectrum X feature investigation

Initial assessment on 2026-11-02. These are proposed priorities, not claims
that the model implements the listed features. Keep the current direct
Ethernet topology for endpoint work.

| Priority | Candidate | Model work and acceptance criterion |
| --- | --- | --- |
| First | Reliable stock RDMA foundation | Increase outstanding WRITEs, validate queue wrap/CQ backpressure, QP error/flush and resource lifetime, and inject loss/duplicates. Verify data and completions under faults before adding specialized features. |
| First | GPU memory registration and visibility | Trace a GPU allocation through DMA-BUF or peer-memory registration into NIC DMA. Check invalidation and GPU/NIC synchronization. Re-run the byte test on real RTX Pro memory when hardware is attached. This is a prerequisite for GPU workloads, not a Spectrum-X-specific algorithm. |
| Next | Out-of-order receive/data placement | Investigate the stock configuration and transport format. Inject reordered segments and verify correct final placement, duplicate suppression, bounded receive state, and completion only after all required data arrives. Bounded reordered reception with ordered DMA is implemented; hardware-specific out-of-order placement remains unqualified. |
| Next | Congestion signals, pacing, and telemetry | Start with ECN/CNP semantics, per-QP pacing, observable counters and fault injection. Separately identify the selected Spectrum-X profile's RTT/probe and algorithm requirements. Generic RoCE congestion control alone is not Spectrum-X algorithm compatibility. |
| After that | Multiple planes and failover | Add multiple logical links/queues only when evaluating NIC plane selection. Test congestion feedback, path loss, reordering, and recovery while preserving memory/completion correctness. Multiple physical ports alone do not establish hardware PLB support. |
| Workload driven | QoS and isolation | Implement priority classification, queue scheduling, and PFC behavior only as required by the chosen profile. Test competing flows, pause/resume and isolation. A functional model cannot substantiate hardware performance claims. |
| Alongside features | Stock configuration and observability | Choose exact driver, firmware-facing ABI, DOCA components and Spectrum-X profile. Implement the capabilities, configuration operations, counters and reset persistence those tools actually use. Do not acknowledge settings without implementing their effects. |
| Later | DPA and ASTRA control | Define one concrete stock software workload and its required runtime/control interfaces. Preserve separate BlueField and ConnectX models; specify ownership, provisioning, reset and recovery. The initial feature list does not assume arbitrary DPA programs can run on the ConnectX-9 model. |

The concurrent stock WRITE and fault-injection experiment now passes. The
next experiment is logical-plane withdrawal/resumption, following the infra
controller assessment. Investigate
the GPU registration boundary in parallel with that work; real GPU migration
may require generic device-SDK DMA changes, while mlx5 registration and RoCE
mechanisms belong in the vendor library. Keep device policy and ASTRA ownership
in their separate models. Shared memory/queue mechanisms are now extracted; new device policy remains
in its owning model.

### Evidence and unresolved compatibility choices

- NVIDIA describes endpoint reordering/data placement as part of Spectrum-X
  adaptive routing. This motivates the receiver work; it does not specify
  enough wire details to implement a hardware-compatible extension by itself.
  [Spectrum-X overview](https://developer.nvidia.com/blog/optimize-large-scale-ai-workloads-with-nvidia-spectrum-x/).
- NVIDIA describes RTT/ECN-based congestion response and NIC plane selection
  using queue and per-plane telemetry. Exact algorithms, configuration and
  wire support must be tied to a software release.
  [Spectrum-X control loops](https://developer.nvidia.com/blog/giga-scale-ai-ethernet-evolution-spectrum-x-ethernet-rewrites-rules/).
- Network Operator 26.7 uses versioned external profiles for NIC tuning.
  Its documentation labels ConnectX-9 Spectrum-X support Tech Preview and
  requires profile coverage for device ID 1025; hardware multiplane also
  depends on DOCA xPlane support for that NIC. This describes that operator
  release, not a blanket statement about all ConnectX-9 software.
  [NIC configuration](https://docs.nvidia.com/networking/display/kubernetes2670/spectrum-x/spectrum-x-configuration.html).
- GPU memory registration, lifetime and ordering need explicit treatment.
  The application chooses the GPU allocation; the NIC operates through the
  registered address and key. Host-RAM success cannot prove that the emulated
  DMA backend can access the physical GPU allocation.
  [GPUDirect RDMA](https://docs.nvidia.com/cuda/gpudirect-rdma/index.html).

Open decisions: which ConnectX-9 Spectrum-X software/profile version to target;
which stock application should follow perftest (for example a selected NCCL
collective); whether we need functional configuration/control compatibility,
network-algorithm experiments, or both. Additional verbs and GPU-initiated
networking should follow that application's actual requirements. No new
commits, pushes or PR edits are part of this investigation.

## Infra controller driven requirements and formal validation

See [the source assessment](spectrum-x-infra-controller-assessment.md) for
implementation references, the revised order, and the formal acceptance gate.

- [ ] Resolve the BF4 ASTRA flavor's external `ra2.2-runtime` profile and stock
  Weave/Xplane service versions before selecting the compatibility target.
- [ ] Support stable CX9 host/DPU identities and ASTRA ownership activation,
  including the platform Redfish and power-cycle boundary.
- [ ] Qualify four-plane HWPLB configuration, one VF, and plane maintenance
  with real forwarding effects, isolation, and verified recovery.
- [ ] Trace and qualify stock Weave PF/VF/OVS tenant attachment behavior;
  keep the S-VPC MQTT path separate from ASTRA.
- [x] Build and check bounded TLA+ models
  of windows, loss/reorder/duplicates, ACKs, DMA, completion, retry limits,
  wrap, key/QP reuse and teardown. State liveness assumptions explicitly.
- [x] Map the checked model to the implementation and convert model traces
  into deterministic regression tests; bounded TLC success alone does not
  establish implementation correctness.

## Out of order recovery implementation

- [x] Check bounded TLA+ receive/ACK/retry and connection-lifetime models,
  including expected failures for early ACK, duplicate replay and QPN reuse.
- [x] Implement shared RC sequencing with a sixteen-packet window, ordered DMA,
  cumulative ACKs and pipelined WQEs in ConnectX-9.
- [x] Add regression coverage for holes, wrap, duplicate overlapping WRITEs,
  invalidation, stale/unsent ACKs, retry exhaustion, CQ pressure and retirement.
- [ ] Qualify plane withdrawal/resumption after implementing logical planes;
  wire fault injection alone does not establish HWPLB or Xplane integration.

See [the recovery report](connectx9-recovery-report.md) and the linked TLA+
README for model assumptions and the mapping to implementation tests.

- [x] Pass stock WRITEs with 32 host outstanding requests and 64 iterations
  at 256/4097/65536 bytes in both directions, both normally and with verified
  loss, duplication and reordering. Verify all cyclic receive slots and cleanup.

## ASTRA software discovery

See [artifact discovery](astra-software-deliverables.md) for exact image digests,
chart inspection, control interfaces and deployment papercuts.

- [x] Locate and anonymously verify public Weave v26.8.0 and Xplane 3.5.0041
  manifests for ARM64/AMD64; download charts and render both Weave roles and Xplane.
- [x] Locate upstream BF4 `RA2.2-runtime-only` reference profile.
- [ ] Resolve its differences from NICo's required `RA2.2-runtime` profile.
- [ ] Obtain a matched BF4 OS ISO, PLDM/NIC firmware and service-version set.
- [ ] Qualify Xplane maintenance socket/API compatibility with the NICo agent.
- [ ] Select a DPF lab compatible with the host architecture and intended
  BF4/CX9 topology; existing standalone lab requires native ARM64.

- [x] Deploy an isolated ARM64 service-inspection VM on spark4; pull pinned
  stock images, install DOCA OVS and query the Weave DHCP API. See
  [bring-up report](astra-spark4-bringup.md).
- [ ] Supply real modeled NIC/underlay/plane topology for Weave flow controller
  and Xplane; both reject the empty inspection topology.

## Stock services on modeled NICs (2026-11-02)

- [x] Boot ARM64 BF3/CX9 diagnostic stack on spark4 with stock host drivers.
- [x] Verify Weave DHCP and attachment create/delete/recreate affect forwarding:
  5/5 replies, 0/3 while deleted, 5/5 restored. See `astra-nic-bringup.md`.
- [ ] Implement genuine CX9 multiport/plane identity and management ownership
  required by stock Xplane; each group requires two or four uplinks.
- [ ] Test Xplane maintenance/control against real modeled plane forwarding.
- [ ] Reproduce mlx5_ib load/switchdev ordering and make startup repeatable.
- [ ] Gate service readiness on OVS port health plus actual traffic, not just
  Weave PHASE_READY. Cover OVS/service restart recovery.
- [ ] Validate MTU/queue limits and stock provider packaging before jumbo/RDMA
  qualification of this new ARM64 service lab.
- [ ] Port GPU registration/DMA selection from mock memory to the two RTX Pros
  when mounted; determine how the SuperNIC selects GPU memory and issues reads.

## CX9 ECPF ownership baseline (2026-11-02)

- [x] Expose separate host PF and management ECPF on one device instance;
  stock mlx5 probes both without driver modifications.
- [x] Verify ECPF driver unbind blocks host traffic and rebind restores it.
- [x] Complete 384 stock RDMA WRITEs through the managed PF after rebind;
  verify all six destination buffers. See `connectx9-ecpf-report.md`.
- [x] Use discovered verbs names and tmpfs-backed mock memory on Ubuntu 24.04;
  ext4-backed long-term writable memory registration returns EFAULT.
- [x] Implement the fixed host-function inventory command shared with BF3:
  one host PF, zero VFs, enable policy, and DEVX context/role checks.
- [x] Give kernel XRC SRQ and RMP resources disjoint SRQ numbers in BF3/CX9;
  exercise simultaneous lifetime so stock mlx5_ib teardown can release both.
- [x] Move the managed CX9 Ethernet uplink to the ECPF and route host frames
  over authenticated, bounded peer transport with control-message progress.
  See `connectx9-managed-uplink-report.md` for validation and limits.
- [x] Add authenticated fixed host-vport context/state observations and read
  queries on the ECPF, including MTU updates and disconnect withdrawal. See
  `connectx9-remote-vport-report.md`.
- [ ] Add representor queues, remaining remote vport commands and enforced
  shared steering ownership; vport discovery alone is not Xplane support.
  - [x] Put the ECPF model in the packet path with kernel-owned FDB rules,
    source-vport/SQ matching and manager TIR/RQ delivery. Model tests cover
    allow/drop/restore and manager DMA/completions; switchdev remains disabled.
    See `connectx9-fdb-packet-path-report.md`.
  - [x] Add bounded remote UC/MC/VLAN lists and manager-owned one-shot vport
    change events, with EQ backpressure handling. Event delivery is model-tested;
    see `connectx9-vport-lists-events-report.md` for live validation scope.
  - [x] Add host eswitch administrative state separately from HCA enable,
    with immediate manager enforcement and authenticated host-side application.
    See `connectx9-vport-policy-report.md` for validation boundaries.
  - [x] Add authenticated other-function current/maximum general HCA capability
    reads from the actual host PF. Other capability groups remain unsupported.
    See `connectx9-host-capabilities-report.md`.
  - [x] Add ESW_FUNCTIONS_CHANGED notifications for host HCA grant changes,
    with per-EQ retry/coalescing and retirement/reset safety. Model-tested;
    capability advertising remains disabled.
  - [x] Add read-only ESW context queries for self/manager, host and uplink;
    unsupported S-VLAN/metadata writes still fail. See
    `connectx9-eswitch-discovery-report.md`.
  - [x] Supply authenticated current/maximum remote GENERAL_2 observations;
    stock eswitch setup queries them because the profile advertises `hca_cap_2`.
    See `connectx9-general2-manager-report.md`; management advertising stays off.
  - [x] Add explicit manager NIC context/state read aliases (vport 0xfffe),
    with list bounds and role/selector validation.
  - [x] Add manager ESW and local uplink state selectors with kernel-owned
    DOWN/UP/AUTO policy and independent source/destination forwarding gates.
    See `connectx9-local-esw-state-report.md` for model/live validation limits.
  - [x] Add full-EQ retry to port-change notifications, with bounded per-EQ
    DOWN/recovery preservation, independent progress and retirement/reset safety.
    Saturation is model-tested; see `connectx9-port-event-retry-report.md`.
  - [x] Add kernel-owned host CVLAN insertion-if-absent and stripping, with
    strict context validation, reset lifetime and packet effects before FDB
    matching / after destination selection. Model-tested; the live fixture
    retains disabled VLAN policy. See `connectx9-cvlan-report.md`.
  - [x] Add a bounded read-only uplink NIC context from local port MAC/MTU,
    with empty address lists and no manager/host NIC policy leakage. See
    `connectx9-uplink-context-report.md` for validation and profile limits.
  - [x] Expose bounded ECPF ESW/FDB current/maximum capability queries,
    without enabling general management flags. Verify FDB table exhaustion,
    reuse and independent NIC budget; see `connectx9-switch-capabilities-report.md`.
  - [x] Make configured host MAX capabilities available before host boot.
    Stock eswitch initialization queries them before ENABLE_HCA; live CURRENT
    capabilities still require authenticated observation. See
    `connectx9-boot-capabilities-report.md`.
  - [x] Resolve experimental host startup after controller-first switchdev:
    both stock hosts now initialize after the MAX-capability, FDB level,
    owner-qualified destination and representor-profile fixes. Concurrent boot
    and full management lifecycle remain to be qualified.
  - [x] Capture and fix stock slow-path FDB level 184 rejection: expand only
    the FDB level range to 0–254, with consistent capability/command limits and
    exact-request forwarding regression. See `connectx9-fdb-level-report.md`.
  - [x] Accept validated local VHCA-owner-qualified vport destinations in stock
    SQ forwarding rules; reject foreign owners and malformed qualifiers. See
    `connectx9-vport-owner-report.md` for model and experimental live evidence.
  - [x] Correct ECPF capability profile: omit a separate ECPF representor.
    Controller-only stock switchdev probe now exposes external host PF and
    physical uplink without the health-reporter fault. See
    `connectx9-representor-profile-report.md`.
  - [x] Complete 384 stock RDMA WRITEs through switchdev representors with
    stock TC software redirects; all six destination comparisons pass. See
    `connectx9-representor-profile-report.md`. Bridge offload is still missing.
  - [x] Add opt-in ECPF manager advertising and a controller-first stock
    forwarding fixture. Pass 768 WRITEs before/after controller driver rebind
    plus software-rule withdrawal/restoration; hosts never gain manager flags.
  - [ ] Qualify host startup without controller-first provisioning; stock host
    waits for the HCA grant until the ECPF enters switchdev.
  - [x] Persist fixture IP addresses across package-triggered networkd restarts;
    explicit restart checks and another 768 WRITEs before/after rebind pass.
  - [x] Locate stock TC's unconditional FDB VLAN push/pop capability check.
    Implement bounded VLAN actions and FDB counters with packet tests; see
    `connectx9-fdb-vlan-report.md`.
  - [x] Complete the first 384 stock WRITEs through TC hardware redirects;
    withdrawal/restoration passes. Rebind exposed counter sampling starvation.
  - [x] Correct ECPF bulk-counter discovery to the implemented 128-counter
    query limit; retain strict teardown. Implement two-tag VLAN actions needed
    by this stock driver's VLAN parser, with packet tests.
  - [x] Qualify stock VLAN push/pop, hardware counters and 768 WRITEs with
    controller rebind and rule withdrawal/restoration. All twelve buffers pass;
    final TC counters show hardware packets and zero software packets. See
    `connectx9-fdb-vlan-report.md`. Two-tag edits remain model-tested only.
  - [x] Implement kernel-owned per-vport ingress ACL/SET-C0 and manager C0
    passage, sharing the metadata parser with BF3. Model isolation/lifetime/DMA
    tests pass; see `connectx9-ingress-metadata-report.md`.
  - [x] Qualify untagged stock bridge forwarding with offloaded learned FDB
    entries, 768 WRITEs and controller rebind. Requalify software redirects
    and the original ECPF lifecycle; see `connectx9-ingress-metadata-report.md`.
  - [x] Complete identity-fixed hardware TC repeat: 768 WRITEs, twelve buffer
    comparisons, VLAN push/pop, withdrawal/restoration, rebind and hardware counters.
  - [x] Qualify stock Ubuntu OVS 3.3.9 hardware offload, withdrawal/rebind and
    768 WRITEs on the ECPF/host topology. Both directions report over 4 MiB
    hardware traffic; see `connectx9-ovs-and-astra-boundary-report.md`.
  - [ ] Obtain a matched BF4/CX9 ASTRA release bundle: pinned staging images
    still return anonymous HTTP 401; exact runtime, OS ISO and PSID-specific
    firmware remain unresolved for physical BF4 provisioning. These do not
    block mock firmware-interface development against public service binaries.
  - [ ] Implement bridge VLAN packet reformat; default VLAN attachment warns
    despite successful untagged offload. Keep this distinct from TC VLAN actions.
  - [ ] Add remaining ESW context writes and representor
    capacities, then advertise the supported profile and validate stock
    representor discovery plus OVS steering.
  - [x] Scope the host-HCA forwarding gate to host ingress/destination paths;
    model tests verify manager/uplink forwarding and manager receive DMA while
    the host HCA is disabled. Live switchdev qualification is recorded above.
- [ ] Diagnose intermittent initial connectivity failure after host restart:
  first `cx9-events` run had zero of five replies; same-package full rerun passed.
  Failure-time address/route/neighbor/dmesg capture is now in the fixture. See
  `connectx9-eswitch-discovery-report.md`; cause remains unresolved.
- [ ] Investigate stock driver log failures for ACCESS_REG, MAD_IFC/GSI QP
  setup and asynchronous CREATE_MKEY/cache resource exhaustion captured in
  the remote-vport fixture; successful RC transfers do not cover these paths.
- [ ] Implement the target firmware/profile's PF-to-port-to-plane mapping,
  distinguishing GPU-host interfaces from DPU management interfaces.
- [ ] Qualify full HCA quiescence/reset and manager-disconnect behavior; the
  current gate preserves host resources while blocking packet transport.

## Two-plane Xplane follow-up

- [x] Add opt-in independent host/ECPF plane pairs with shared device identity.
- [x] Stock Xplane discovers both uplinks; maintenance selects actual paths.
- [x] Complete 768 stock RDMA WRITEs across the two selected planes and verify
  twelve destination buffers; prove both-disabled drop and restored forwarding.
- [x] Check maintenance persistence and forwarding after Xplane restart.
- [ ] Qualify OVS backend reconnect without manually restarting Xplane.
- [ ] Support/qualify runtime MAC changes for RDMA endpoint identity.
- [ ] Qualify hardware DOCA multipath, remote failures and DPA independently.
- [ ] Provide common remote RC endpoint before testing in-flight plane failover;
  validate out-of-order recovery with TLA+.

See [two-plane report](connectx9-xplane-two-plane-report.md) for evidence,
software-datapath limits and fixture papercuts. Real RTX Pro memory remains open.

## NICo S-VPC demo

Use NICo features and their stock services to expose device gaps. The lab
adapter is sufficient to drive those experiments; full onboarding is useful
when a feature needs it, rather than a prerequisite for every device test.

- [x] Resume the spark4 NICo controller and verify REST/Core connectivity.
- [x] Add a small DPA VNI pool through the stock admin CLI.
- [x] Create two Spectrum-X partitions through NICo REST and wait for inventory
  reconciliation: `cx9-svpc-demo-a`/12006 and `cx9-svpc-demo-b`/12007.
- [x] Exercise an explicit lab adapter from NICo's allocated VNIs to stock Weave
  OVS attachments on two independent CX9 host/ECPF pairs: same-partition pings,
  cross-partition isolation, withdrawal, recovery and Weave restart passed.
- [x] Capture VXLAN VNI 12006 on the modeled wire and verify 384 overlay RDMA
  WRITEs with six destination-buffer comparisons using host-RAM mock buffers.
- [ ] Onboard the modeled hosts/NICs as actual NICo-managed ASTRA interfaces;
  the existing standalone device fixtures are not yet registered endpoints.
- [ ] Drive stock Weave attachments from the NICo DPU agent and verify revision
  acknowledgement, same-partition RDMA, cross-partition isolation and withdrawal.
- [ ] Add overlapping-address tenant pairs and restart/reconciliation checks.

Device gaps exposed by this workload (2026-11-03):

- [ ] CX9 hardware steering: stock DOCA rejects the uplink after
  QUERY_HCA_CAP `0x100`, opmod `0x37` fails. Implement the required bounded
  HWS resources and execution before enabling their capability gates. The
  rebuilt package reproduces this failure on the unused second plane; the
  probe restores software mode and the working overlay afterward.
- [x] Host representor Ethernet statistics: remote QUERY_VPORT_COUNTER `0x770`
  now reads the authenticated paired host's per-class packet/byte counters.
  Foreign selectors, remote clears, unauthorized roles and disconnected/reset
  peers are rejected. Live stock `ethtool -S` shows positive `vport_*` values;
  model/codec/peer tests and model/peer race tests pass. RDMA-specific vport
  counters remain a separate gap.
- [x] Host identity before frontend initialization: the ECPF knows its configured
  physical host MAC independently of the live host observation. Stock Linux
  discovers both planes' factory MACs with the host VM stopped, then the host
  starts and the packet/RDMA matrix passes. The fallback does not fabricate
  carrier, capabilities or counters. Snapshot version 5 requires matched peers.
- [x] Rebuild both endpoint packages and rerun the full software acceptance
  matrix: all six packet phases and 384 RDMA WRITEs/six buffer comparisons pass.
  Add `resume.sh` to restore the prepared fixture after reboot, including OVS
  software flags and volatile Weave/DHCP directories.

The command-failure inventory is saved as
`/home/awrenn/tmp/nico-svpc-demo/evidence/device-command-failures.json`.
Other rejected initialization probes in that inventory are leads, not yet
classified device defects.

See the [S-VPC example](https://github.com/NVIDIA/vmctl-examples/blob/codex/nico-image-fetch/examples/nico-svpc/README.md) for the exercised
partition stage and the [software packet lab](https://github.com/NVIDIA/vmctl-examples/blob/codex/nico-image-fetch/examples/nico-svpc/PACKET-LAB.md)
for the adapter, observed datapath results and setup papercuts. The full NICo
instance/DPU-agent workflow is distinct from this adapter's acceptance checks.
