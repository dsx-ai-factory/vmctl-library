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
