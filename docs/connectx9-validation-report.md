# Preliminary ConnectX-9 RDMA validation report

The initial validation below is followed by the
[out-of-order recovery report](connectx9-recovery-report.md), which supersedes
the initial stop-and-wait and send-depth-one limitations.

## Result and scope

Stock `ib_write_bw` completed five RDMA WRITEs at each of 256, 4097, and
65536 bytes in both directions between two VMs. All six destination buffers
matched their source buffers. The path uses the Linux mlx5 driver, rdma-core,
registered host RAM, and IPv4 RoCEv2 on one managed Ethernet segment.

The file-backed memory stands in for GPU data. No physical GPU, CUDA buffer,
GPUDirect registration, DPA, or ASTRA execution is covered by this result.
The original mock GPU has identity/fabric state but no usable data memory;
this first fixture therefore uses a file-backed surrogate, not an attached
mock GPU device. Attaching the two RTX Pro GPUs remains an explicit TODO.

## Software tested

The fresh guests ran Ubuntu 26.04 with kernel `7.0.0-30-generic`, distro
`mlx5_core`/`mlx5_ib`, rdma-core/libibverbs/providers `61.0-2ubuntu3`, and
perftest package `25.01.0+0.80-1build1` (tool reports version `6.24`).
The IP interface MTU was 4096; perftest negotiated a 2048-byte RDMA path MTU.
No guest driver or provider patches were installed.

## Implementation

`devices/bf3` and `devices/connectx9` are distinct modules and entrypoints.
Both import `shared/mlx5/protocol`; ConnectX-9 additionally imports the shared
`roce` wire codec. Legacy `devices/mlx5` remains independent. Neither the mock
GPU nor the generic vmctl device SDK depends on this vendor-specific library.
The SDK supplies DMA, PCI, interrupts, events, and network attachment.

ConnectX-9 adds stock-driver RoCE initialization, RC QP transitions, MTT/UMR
registration reuse, local/remote memory-key checks, DMA gather/write,
segmentation, ACKs, duplicate suppression, bounded retries, and send CQEs.
The test disables inline WQEs and uses send depth one. The maximum modeled
WRITE is 1 MiB; the largest live-validated WRITE is 64 KiB.

The shared-library extraction is still incomplete. Memory/queue mechanics
remain harvested copies in each model, and ConnectX-9 retains unused BF3
model internals. Pruning those internals and extracting focused memory/queue
libraries are outstanding cleanup, not a completed clean-room architecture.
BF3-specific packet-router integration tests remain in BF3 and are excluded
from ConnectX-9, whose entrypoint attaches directly to the managed network.

## Reproduction and evidence

Run `bash devices/connectx9/tests/rdma/run.sh /absolute/evidence/directory`
from the library checkout. The fixture records package/kernel versions,
client/server logs, and actual source/destination buffer files. It uses
`ib_write_bw -d DEVICE -x 1 -s SIZE -n 5 -t 1 -I 0`, with `--mmap` and
`--payload_file_path`; the client also receives its peer's IPv4 address.

The receiver's advertised virtual address minus its logged mmap base selects
the destination offset. The checker compares exactly SIZE bytes against the
source mmap beginning, requires varied source bytes, and verifies that the
receiver's own untouched send payload differs. This establishes final buffer
content plus five successful completions; it does not observe every repeated
write independently or constitute a throughput benchmark.

Initial six-case evidence is in the local tmux log
`/home/awrenn/.local/state/codex-tmux/vmctl-cx9-data-compare.log`.
The saved fixture's fresh-stack validation log is
`/home/awrenn/.local/state/codex-tmux/vmctl-cx9-final2.log`; its evidence directory
is `/home/awrenn/tmp/connectx9-rdma-evidence-20261102-retry`.

Unit coverage includes the shared wire codec, existing model regression
suite, remote-key/PD/access/range rejection, corrupt-frame drop, duplicate
re-ACK without replaying DMA, segmented writes, and reset of pending state.
A new negative test found that finite physical memory keys skipped bounds
checks; ConnectX-9 now checks those bounds before DMA. Existing translated
MTT tests also cover noncontiguous pages and per-page write permission.

The fresh-stack run exited 0 with `CONNECTX9_RDMA_WRITE_VERIFIED` and all
six byte checks. `vm ps` and `vm stack ls` confirmed cleanup; only the
unrelated existing BMC lab remains. The evidence includes the run log,
fixture snapshot, and SHA-256 manifest. The complete ConnectX-9 Go suite,
RDMA race tests, shared codec suites, seven staging tests, eight workspace
tests, and four dependency-boundary tests passed. A hash comparison found
all 2359 legacy mlx5 files unchanged.

## Papercuts and missing features

- Fresh guests initially named the RDMA device `mlx5_0`, while rebooted
  guests used `rocep9s0`. The first fresh-stack run failed before transfers
  because the fixture assumed the latter. Device discovery now handles both;
  the failed attempt cleaned up its stack.
- Stock perftest's requested payload differed from the actual source bytes.
  The inspected upstream `create_payload` implementation passes a two-byte,
  non-terminated array to `strtol`; this is a likely cause of the observed
  pattern changes. The fixture preserves the actual source as its comparison
  oracle and leaves the packaged tool unmodified. Requested patterns are not
  a reliable deterministic-byte oracle until that tool behavior is resolved.
- Linux RoCE initialization requires both IPv4 and IPv6 L3 capability bits.
  The prototype advertises them to initialize, but the implemented transport
  is IPv4 only. IPv6 capability fidelity remains a known gap; use GID index 1
  from this IPv4 fixture. RoCE v1 and IPv6 transfers are not qualified.
- Transport support is RC WRITE only. RDMA READ, atomics, SEND/RECV, immediate
  data, inline WQEs, general UD/GSI traffic, congestion control, full QP query
  and modification semantics, resource pinning, and failure/flush behavior
  need further implementation or qualification. Some initialization probes
  are rejected even though the stock port becomes active.
- The initial retry policy was fixed and stop-and-wait, rather than honoring all
  QPC timeout/retry parameters. Fault injection, sustained traffic, queue
  wraparound, CQ backpressure, and interoperability with physical NICs need
  dedicated acceptance tests. Existing roundtrip codec tests are not an
  independent hardware wire-format validation.
- The fixture uses an image tagged `latest`, apt packages, fixed VM/interface
  names and a short server-start delay. Pin inputs and replace the delay with
  readiness detection for routine CI. It requires network access and is not
  a performance test. The local fixture overrides the inherited one-second
  image-validation timeout with five minutes.
- Staging packages shared sources inside each device build module. Unifying
  the two staging scripts and improving native build integration remain work.
- BF3 remains Ethernet-only with its own documented HWS/probe limitations;
  a successful ConnectX-9 WRITE does not qualify BF3 RDMA or future BF4.

## Open question on real GPU memory

How does the Spectrum/ConnectX-9 device select a GPU and perform the source
DMA read (the user's “A read”), and what changes when replacing the mock
buffer with a real GPU? Trace application GPU selection, registration,
lkey/rkey, work-request address, and DMA translation. Validate DMA-BUF or
peer-memory registration, PCIe/IOMMU reachability, lifetime, synchronization,
and vmctl's ability to expose that allocation to the emulated NIC. The
host-RAM test does not establish that this migration will work unchanged.

Subsequent shared-library extraction and fresh live validation are recorded in
the [shared cleanup report](shared-mlx5-cleanup-report.md).
