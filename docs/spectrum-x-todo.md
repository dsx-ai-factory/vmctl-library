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
- [ ] Extract further memory/queue mechanisms as the SuperNIC needs them.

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

- [ ] Prune unused BF3 internals from ConnectX-9 and extract focused shared
  memory-registration and queue mechanisms; currently only field codecs and
  RoCE framing are shared.
- [ ] Resolve IPv6 capability mismatch, unsupported probes, QP resource pinning,
  and full query/error/flush semantics before widening compatibility claims.
- [ ] Add loss/retry, sustained traffic, queue-wrap and CQ-backpressure tests.
- [ ] Pin live-test inputs, resolve perftest payload parsing, and improve
  fixture readiness and interface discovery.
