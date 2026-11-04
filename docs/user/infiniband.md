<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# InfiniBand device

The experimental InfiniBand component models a direct connection between two
single-port ConnectX-5-compatible HCAs (`15b3:1017`, PCI class `0207`). Each HCA belongs to a separate VM. The device
uses vmctl's authenticated attachment transport for IB traffic; a separate
Ethernet network carries test coordination.

This is an experimental direct-link implementation. ARM64 and AMD64 standalone
workflows have passed with stock Linux drivers, OpenSM, RC/UD transfers,
selected memory-protection checks, and endpoint restart. Both architectures
also passed the broader resource, isolation, peer-loss, fault-injection, and
native Ethernet coexistence workflow. See the
[recorded validation](#recorded-validation) for the tested profiles and the
[implementation and acceptance contract](../../devices/infiniband/README.md)
for the broader qualification gates, including isolation and fault injection.

## Source ownership

- `vmctl-library/devices/mlx5` owns the device, including the `cmd/mlx5-ib`
  entrypoint with fixed attachment ports `a` and `b`.
- This repository owns the device documentation and acceptance contract.
- [vmctl-examples/examples/infiniband](https://github.com/NVIDIA-dev/vmctl-examples/tree/main/examples/infiniband)
  owns the guest image, two-VM stack, and executable acceptance workflow.
- vmctl core owns the native PCI/DMA/interrupt SDK and lifecycle facilities.

The example declares one logical cable device and binds one port to each VM.
There is no Ethernet `network` binding on either HCA. The stack adds no schema
fields, and the initial fixture does not need a DPU or RShim.

The firmware profile retains the XRC capability bit because the stock driver
uses reserved XRCD handles during initialization. XRC data QPs remain explicitly
unsupported. Likewise, the driver's default shared-receive resources exist for
initialization; this does not provide application SRQ data traffic.

The data path supports RC SEND/RECV, RDMA READ/WRITE, eight-byte
compare-and-swap/fetch-and-add, UC SEND/WRITE, and UD unicast. Local QPs and the
authenticated cable peer can use LID addressing or unicast global address handles.
UD receives reserve the standard 40-byte GRH prefix and report `IBV_WC_GRH` when
a GRH is present. The global path validates both source and destination GIDs;
multicast and routing between subnets are not implemented.

RC and UC messages are limited to 1 MiB and segmented at the QP's MTU; UD
messages must fit the active port MTU. Supported MTUs are 256 through 4096 bytes.
The device advertises 128 verbs QPs, with 127 ordinary QP slots and one slot
reserved for the stock driver's UMR QP, 128 protection domains, 128 completion
queues, 128 user contexts and transport domains, 1,024 maximum application work
requests, and read/atomic depth 16. Execution within an
RC QP is serialized; the depth permits queued requests, not parallel hardware
execution. Buffered requests and read replies are bounded to 8 MiB per HCA,
with separate bounded packet/completion queues. Application capacity is lower
than the total resource limits because the stock driver owns reserved resources.

An ACK timeout of zero disables the RC acknowledgement timer, as required by
the verbs interface. Finite timeout values retain bounded retries; explicit
receiver-not-ready and sequence NAKs still trigger retries with the ACK timer
disabled. Applications that select an infinite timeout remain responsible for
cancelling stalled work or destroying the QP.

The HCA supports 16,384 memory-key records, including the stock driver's cached
registrations. An unused cached record reserves translation capacity without
allocating a page table. Tables grow when the driver supplies mappings, with
262,144 entries per key and 4,194,304 allocated table entries (32 MiB) across the HCA.
Failed updates preserve the existing registration; destroying keys or resetting
the HCA releases their table storage. These bounds are separate from the 1 MiB
message limit and the 8 MiB buffered-data limit.

Send descriptors can occupy up to 512 bytes, allowing ordinary inline SENDs
through the stock mlx5 provider. Actual inline and scatter/gather limits depend
on QP type and the provider's descriptor overhead; applications must use the
capabilities returned when they create the QP.

Atomics enforce the MR's remote-atomic permission independently of remote
read/write permissions. They are serialized across QPs on one HCA, return the
original value in host byte order, and replay cached replies after a lost ACK
without executing the operation twice. They do not provide atomicity with guest
CPU accesses or another HCA. UC retains unreliable delivery: local send completion
does not establish receipt. Cable/QP lifetime retirement flushes UC work and
requires fresh connected resources, without fabricating an RC retry error.

Extended CQs support the stock `IGNORE_OVERRUN` option; ordinary CQs retain
overrun events and QP failure behavior. Multicast, immediate-data operations,
IPoIB, RDMA CM, application SRQs, XRC/DC traffic, and GPU/RoCE features remain
outside this profile. The new upstream qualification workflow records each
selected test, explicit skips, and the discovered tests outside its profile;
passing a profile is not full InfiniBand or ConnectX hardware certification.

## Prepare the host

Use an amd64 or arm64 Linux host with readable/writable `/dev/kvm`, the managed native
device frontend, Go and the device build prerequisites, and the installed `vm`
in `PATH`. Confirm that this client matches the running user daemon. If the
service specifies `VM_STATE_DIR`, export that same value for the workflow. The fixture
checks that identity and runs `vm doctor`; it refuses TCG and does not replace
the host daemon. Changes to core or its SDK must use the disposable nested-KVM
development workflow described by vmctl's repository guidance.

Build or import the native parent `library/ubuntu-26.04-amd64:latest` or
`library/ubuntu-26.04-arm64:latest` image first. The scripts select the matching
`infiniband/guest-amd64:latest` or `infiniband/guest-arm64:latest` fixture from
the host architecture. ARM hosts also need `/usr/share/AAVMF/AAVMF_CODE.fd` and
the matching variable-store firmware file. Each image installs stock
`mlx5_core`/`mlx5_ib` kernel support, rdma-core/libmlx5, OpenSM, InfiniBand
diagnostics, and perftest. OpenSM is masked as a boot service so the fixture can
observe a fresh subnet before starting an SM. No driver or verbs-provider
substitute is installed.

The current image recipe follows the Ubuntu archive and records the installed
package versions inside the image. It is a development fixture, not a frozen
compatibility baseline. Before publishing acceptance results, freeze the chosen
parent image and package inventory and record their exact hashes/versions.

## Build and run the standalone fixture

Use the examples repository's source workspace with explicit checkouts while
these changes are unmerged. The wrapper composes core, library, and example
sources without changing their recorded dependency pins:

```sh
cd /absolute/path/vmctl-examples
VMCTL_LIBRARY_SOURCE=/absolute/path/vmctl-library \
VMCTL_CORE_SOURCE=/absolute/path/vmctl \
./source-workspace -- bash -ceu '
  bash examples/infiniband/build.sh
  bash examples/infiniband/test.sh
'
```

Image builds reuse valid caches. Before invoking `vm image build`, `build.sh`
copies the single authored `guest/conformance.c` into the selected build
context's ignored `inputs/` directory. Each context then contains all its own
inputs, and its image recipe compiles the probe against stock libibverbs inside
the guest. No host-built probe binary is substituted.
The wrapper holds its source-workspace lock for the whole command so concurrent
runs cannot replace sources during an active test. The commands use the default
user state directory or the caller's `VM_STATE_DIR`.

The fixture refuses to reuse an existing `infiniband` stack or either VM name
(`infiniband-a`, `infiniband-b`). It owns the VMs it creates and removes them on
success, failure, or interruption, including partially completed startup. A
cleanup failure makes the run fail and appears separately in its report.

## What the acceptance workflow checks

1. Verify real sysfs, uverbs, and umad interfaces with the IB link layer, distinct
   port GUIDs, and a cold-start state that is not ACTIVE. Capture kernel module
   and userspace versions, PCI discovery, and `ibv_devinfo` output.
2. Start stock OpenSM on HCA A's discovered port GUID. Wait for it to report
   `SUBNET UP` and for both ports to become ACTIVE with distinct usable LIDs.
   Both conditions share a 90-second deadline: OpenSM can activate ports before
   completing the sweep and writing its success record.
3. Run stock `ibv_rc_pingpong -c` in each direction, in polling and completion
   event modes, for 1, 1024, 4096, and 4097-byte messages. Both processes must
   exit successfully and report all 1,000 iterations and the expected bytes.
   TCP over management Ethernet exchanges connection metadata; payloads use
   the emulated RC QPs.
4. Run the compiled `ib-conformance` probe in both directions. RDMA WRITE and
   READ verify all 8 KiB of the registered buffers after a 1 KiB transfer at an
   unaligned offset crossing a page boundary. UD verifies the payload, receive
   length, and 40-byte reserved prefix with `IBV_WC_GRH` clear. These
   LID-only cases leave the reserved prefix unchanged; the upstream profile
   separately exercises global address handles. Negative scenarios exercise invalid lkey/rkey,
   stale rkey, missing remote read/write permission, cross-PD access, an
   out-of-range write, and an incorrect UD Q_Key. Each requires the expected
   error completion or drop and verifies that unauthorized memory is unchanged.
   The stale-key case attempts access while the MR is deregistered, then creates
   fresh QPs and verifies a new registration using its returned rkey. A stock
   driver's MR cache can reuse the same full key after re-registration; the test
   records both keys without assuming they differ.
   Each scenario uses fresh resources and bounded waits. The harness verifies
   that the image's recorded probe source matches the working source, and that
   its installed binary matches the recorded build hash.
5. Save the old native and guest logs, stop only endpoint B, and require A to
   observe a non-ACTIVE port with its physical link down within 30 seconds.
   Start B again with KVM and allow up to five minutes for a guest command over
   SSH to succeed, retaining connection-attempt logs. Both node and port GUIDs
   must remain stable. The existing OpenSM in A must restore both ACTIVE ports
   and record a new successful sweep within 90 seconds. Fresh bidirectional RC
   polling/event tests and RDMA WRITE/READ/UD payload checks must then pass.
   Preserve native logs from both sides of the restart.
6. Query each HCA's standard and extended performance-management counters
   before and after traffic. Extended transmit/receive packet and data counters
   must increase. Each guest also queries its peer's discovered LID and requires
   nonzero extended counters. The firmware MAD handler supplies complete PMA
   replies from the model's counters; counter-clear SET requests are unsupported.
7. Retain kernel/SM/native/serial logs and the structured report, then remove the stack and
   check that both VM names are absent.

The workflow covers parts of discovery, subnet bring-up, messaging, remote
memory, and protection. It does not claim the full IB-01 through IB-08 acceptance
contract. The [broader workflow](#broader-guest-qualification) adds separate guest
tests for selected fault, resource, isolation, lifecycle, and coexistence cases.
IPoIB/RDMA CM and higher-level applications are later
milestones; perftest throughput is not a physical performance claim.

Each run writes `examples/infiniband/output/<UTC timestamp>/report.json` in the
composed workspace and the exact command logs. `source-snapshot.json` records
fresh SHA-256 hashes of the device and fixture working source used by the run;
`workspace-composition.json`, when present, records the starting repository
revisions separately. The composition file alone does not identify later staged
source edits. Pass `--output /absolute/new-directory` to `test.sh` to choose a
different artifact directory. Keep failures and their logs when investigating.

The component accepts `log_level` in the logical device's `parameters` map with
values `off` (default), `error`, and `debug`. Debug records firmware command metadata and a
bounded request prefix in the native runtime log; it does not record RDMA payload
buffers. The harness reads the current runtime log path from `vm ps --format
json`, saves at most the last 16 MiB of each fixture VM's log, and records any
truncation before removing the stack. `vm logs` supplies the separate serial
console log.

The example's host-safe harness checks can run without KVM:

```sh
bash examples/infiniband/tests/harness/test.sh
```

This entrypoint runs all host-safe IB regressions: cleanup ownership and signal
cancellation, source/log evidence, fault and isolation checks, lifecycle
deadlines, and Ethernet integrity/control validation. They do not execute a VM
or establish guest compatibility.

## Broader guest qualification

`examples/infiniband/extended.sh` exercises selected resource, isolation,
lifecycle, injected-fault, and Ethernet-coexistence cases. This is a separate
qualification workflow; adding these tests does not establish a successful live
run or completion of the full IB-01 through IB-08 contract. Consult the recorded
results for the groups actually exercised on a given source snapshot and image.

The default run creates six VMs: two independent two-HCA IB fabrics and two
native mlx5 Ethernet endpoints. Fault profiles use a separate temporary pair,
removed between profiles, for a maximum of eight concurrent VMs. Each VM uses
two vCPUs and 2 GiB RAM: allow 16 vCPUs and 16 GiB guest RAM at peak, plus host
and build overhead. Every VM requires native KVM. The workflow selects the
cached guest image matching the host architecture and uses the matching
installed client/daemon checked by the standalone workflow.

The Ethernet device descriptor also requires the generated mlx5 option ROM.
Use the existing pinned build recipe, with its iPXE working directory outside
the composed source tree so downloaded third-party sources do not enter the
fixture's device-source snapshot. On an x86_64 host the recipe requires the
`aarch64-linux-gnu-` cross toolchain for this ARM64 ROM artifact. The Ethernet
guests themselves still use the host's native architecture.

```sh
cd /absolute/path/vmctl-examples
VMCTL_LIBRARY_SOURCE=/absolute/path/vmctl-library \
VMCTL_CORE_SOURCE=/absolute/path/vmctl \
./source-workspace -- bash -ceu '
  export IPXE_BUILD_DIR="${IPXE_BUILD_DIR:-$(mktemp -d /tmp/vmctl-ib-ipxe.XXXXXX)}"
  bash devices/mlx5/cmd/mlx5-device-uefi/build-rom.sh
  bash examples/infiniband/build.sh
  bash examples/infiniband/extended.sh --output /absolute/new-artifact-directory
'
```

The normal image build preserves valid cache entries and rebuilds the guest
probe when its source changes. Keep a previously chosen `IPXE_BUILD_DIR` to
reuse that recipe's downloaded archive and build intermediates. The output
directory must be new; it contains generated manifests, source/image evidence,
command logs, and `report.json`.

With no `--group`, all five groups run. Repeat `--group` to select a subset,
for example `--group resources --group coexistence`. Such a run is partial:
`selected_groups` and `not_run_groups` in its report identify its coverage.
Selecting only `coexistence` does not exercise the omitted IB fault or lifecycle
phases.

| Group | Required evidence |
| --- | --- |
| `resources` | Bounded RNR exhaustion (completion status 13), ACK retry exhaustion against an allocated INIT guard (12), explicit peer QP RESET/lifetime retirement (flush status 5), QP error flushing, ordered and concurrent transfers, SGE/page boundaries, segmented READ, CQ overrun, and measured QP allocation failure followed by resource recovery. The peer RESET case first completes a verified RC warmup to bind the peer lifetime, resets the receiver, observes sender ERROR through QUERY_QP, then requires a new SEND to flush with status 5. It tests submissions after observed retirement; accepted in-flight work is covered separately by `lifecycle`. Guard states and sentinel buffers are checked; each peer RESET direction is followed immediately by fresh transfers on the same fabric. |
| `isolation` | Two fabrics deliberately reuse receiver LIDs and QPNs. Receiver QPs remain in INIT with guarded buffers while clients use the other fabric's connection metadata. Direct sysfs samples must stabilize without generating IB packets. Each sequential attempt must increase the local receiver's rejection counter while the foreign receiver's accepted packet/data and rejection counters remain exactly unchanged. Both guards must retain their state, sentinel contents, and empty CQs. Remote management queries to the reused LID must identify only the local fabric peer's node GUID, and both fabrics must recover with fresh transfers. |
| `lifecycle` | Force-stop the peer with `vm kill` while one admitted SEND remains pending, require the surviving client to report its bounded error completion and link-down, then restart the peer, retain GUID identity, resweep with OpenSM, and verify fresh transfers. This preserves the VM identity and tests abrupt loss; the standalone workflow covers graceful endpoint restart. This group does not qualify PCI function reset or driver unbind/rebind. |
| `faults` | Apply request loss, duplication, malformed traffic, multipart READ-response reordering, retry-exhausting loss, and UD loss. Require matching native `mlx5-ib-fault` records with `applied: true`, expected guest completion/buffer behavior, and successful fresh-resource recovery. A configuration record or expired reorder hold cannot pass the test. |
| `coexistence` | Keep one continuous, content-checked, bidirectional Ethernet stream running across the selected IB phases. Both endpoints must advance at each checkpoint and finish with matching byte/round counts and crossed transmit/receive SHA-256 digests. |

The isolation check pauses each fixture's OpenSM while comparing receive
counters, then resumes management and verifies recovery. It reads
`ports/1/counters/port_rcv_packets`, `port_rcv_data`, and `port_rcv_errors`
through sysfs, which invokes the driver's firmware MAD handler directly.
`perfquery` sends management packets and would perturb these measurements.
Session admission can reject an INIT-bound request before accepted-packet
accounting, so the rejection counter is necessary both to locate the attempted
traffic and to detect rejected arrivals on the foreign fabric. Counter resets,
decreases, saturation of the 16-bit error counter, and continuing query-only
drift fail the proof. Unchanged guarded buffers alone cannot prove cable
containment. Separate positive
checks exercise the unaffected IB fabric during resource/fault phases and while
the primary peer is stopped. The Ethernet stream uses stock `mlx5_core` on two
native `mlx5-direct` DPU attachments, each selected by its exact PCI identity
and dedicated MAC. Socket binding with `SO_BINDTODEVICE`, the direct route, and
the actual local/peer addresses must all identify that Ethernet test interface.
It never substitutes management Ethernet for the native NICs or TCP payloads
for the IB verbs transfers.

The runner refuses existing fixture stack/VM names, owns only the resources it
creates, and stops its background commands before removing its stacks after
success, failure, or interruption. Cleanup and evidence-collection failures
fail the run. Native, kernel, SM, serial, and command diagnostics are retained;
command/native log files preserve their raw bytes, including non-UTF-8 serial
output. Native log capture retains at most 16 MiB per capture and records any
truncation. Preserve failed-run artifacts alongside successful results.

## Model checks

Run the device module's regression checks from `vmctl-library/devices/mlx5`
on Linux with the repository's pinned SDK dependency initialized:

```sh
go test ./...
go test -race ./model ./ib/...
go vet ./...
```

These include the existing Ethernet model tests and deterministic IB tests for
segmentation, retries, keys and permissions, stale sessions, queue limits,
completion ordering, local delivery, and reset behavior. They complement the
separate guest qualification runs; the [recorded validation](#recorded-validation)
identifies which live cases passed on each tested profile.

## Bounded fault injection

Fault injection is opt-in and disabled by default. Configure it in the existing
logical device's `parameters` map; these settings are shared by its attachments.
`fault_port` selects which attachment alters incoming cable traffic. With its
default value `b`, traffic from A to B is eligible; local delivery within an HCA
is unaffected. Both attachments validate the configuration before enabling the
HCA. This uses existing device parameters and adds no stack schema fields.

For example, this device definition reorders a pair of packets in the first
eligible multipart RDMA READ response arriving at B:

```yaml
devices:
  cable:
    build: ../../devices/mlx5/cmd/mlx5-ib
    parameters:
      fault_port: b
      fault_mode: reorder
      fault_target: rc-read-response
      fault_count: "1"
      fault_skip: "0"
```

Initiate that READ from B, with a transfer larger than the QP's MTU, so its
response travels from A to B. The build path above assumes the composed
`examples/infiniband` workspace used by the standalone fixture.

| Parameter | Default | Accepted values |
| --- | --- | --- |
| `fault_mode` | `off` | `off`, `drop`, `duplicate`, `reorder`, `malformed` |
| `fault_port` | `b` when enabled | `a` or `b` |
| `fault_target` | Required when enabled | `rc-request`, `rc-response`, `rc-read-response`, `ud` |
| `fault_count` | `1` when enabled | Decimal integer from `1` through `1024` |
| `fault_skip` | `0` | Decimal integer from `0` through `1048576` |

`rc-request` selects RC SEND/WRITE packets and READ requests. `rc-response`
selects ACK/NAK packets and READ responses; `rc-read-response` selects only READ
responses. With `reorder` and `rc-read-response`, ACKs and single-packet READ
responses bypass injection without spending the skip or fault budget. Only the
first packet of a multipart response can start a hold; a later packet with a
different PSN from the same QP lifetime must overtake it to count as reordering.
`ud` selects application UD datagrams. QP0/QP1 management traffic and cable or
QP-session control messages always bypass injection.

`fault_skip` passes the first eligible packets unchanged. The next eligible
packet binds the injector to that source/destination QP pair and both generation
tags. Other QPs and newly created QP lifetimes remain unaffected, so recovery
can use fresh resources even if some fault budget remains. HCA reset or cable
reconnect discards held frames and does not rearm a bound injector. A new native
attachment starts a new configured budget. To disable injection, remove the
fault parameters, or set only `fault_mode: off`; accompanying fault parameters
are rejected while disabled.

`drop` discards selected incoming frames; `duplicate` queues one additional copy.
`malformed` changes an IB header field so the normal parser rejects the frame
before guest-memory access. `reorder` holds one frame with a 10 ms deadline,
delivering the next eligible packet first when available. An expired hold is
released normally on the next frontend pass. Each hold spends one scheduling opportunity,
including when it expires without reordering. The injector retains at most two
bounded frames, preserves normal session/protection validation, and never
creates guest completions itself. RC recovery still depends on its normal
retry protocol; a dropped UD datagram must not produce a remote receive CQE.

The native log emits `mlx5-ib-fault ` followed by one JSON object for each
configuration or fault action. Records include `version`, `attachment`, `mode`,
`target`, `action`, `applied`, `eligible_packets`, `skipped_packets`,
`faults_scheduled`, `faults_applied`, `remaining`, QPNs, generation tags, `psn`,
and `opcode`. An applied reorder also records `second_psn`. They contain no
payload, guest address, or memory-key values and do not require debug logging.

A qualification test must find the expected `drop`, `duplicate`, `malformed`,
or `reorder` action with `applied: true`, then independently check guest
completion status, complete buffer contents, and recovery. A `configured`,
`reorder_hold`, `reorder_timeout`, or discard record has `applied: false` and is
not evidence that the requested fault occurred. These controls and their model
regressions provide test infrastructure; they do not establish successful guest
fault qualification by themselves.

## Recorded validation

### PCI function reset candidate, AMD64, 2026-11-04

Core revision [`83e0cd9a`](https://github.com/NVIDIA/vmctl/commit/83e0cd9a34b7a845013617f870dea7e7e2ef76ec)
adds guest-visible PCIe Function Level Reset (FLR).
The quiesced reset profile passed in two AMD64 Linux/KVM guests: three resets
per endpoint, six resets total. Each reset selected only `flr` through the
kernel's `reset_method` interface, completed the sysfs reset, and restored the
original method list. No bus-reset fallback was used.

The workflow stops OpenSM and unbinds the affected driver before resetting,
then rebinds that driver and starts a fresh OpenSM sweep. Node/port GUIDs and
guest boot identities remained stable; unrelated PCI bindings and management
network state matched their baselines. Forty-two content-checked transfer
pairs passed: six before reset and six after each reset, covering RDMA
READ/WRITE and UD in both placements. Both fixture guests were removed, and
the inner runtime identity and empty VM inventory matched their baselines.
The disposable outer VM was also removed, preserving the host daemon and its
empty VM inventory. An independent audit verified all 472 command results,
84 endpoint payload records, and exact source/runtime identities. Existing
optional vendor-management and unsupported IPoIB/SRQ warnings remain.

Core callback tests cover FLR trigger widths, IRQ and deferred-callback reset,
PF/VF reset scope, and terminal event failure. Removing the FLR dispatch makes
the new C regression fail; the candidate passes. Linux library module tests and
reset race tests also passed, including stale memory keys, queued writes,
unpublished completions, cable generations, and fresh resource reuse.

The [candidate validation record](../validation/infiniband-pci-flr-20261104.json)
identifies the tested source manifest, frontend source hash, runtime BuildID,
binaries, image layers and reports. This result requires that core candidate;
the earlier installed runtime below did not expose FLR. It qualifies quiesced
AMD64 reset and recovery only. Live-driver/in-flight guest reset, uninterrupted
Ethernet traffic, ARM64 guest FLR, and guest SR-IOV reset remain unqualified.
No upstream compatibility suite was rerun by this reset profile, and it does
not broaden the supported InfiniBand transports or application workloads.

### Upstream compatibility extension, 2026-11-04

The selected direct-link profiles passed on native AMD64 and ARM64 Linux/KVM
using stock guest drivers, OpenSM and providers. Both architectures tested the
same 540 authored source files: library implementation
`70eae1e4439e027cffe6f21002bd102374e46431` and example workflows
`a960696a640c853980f99ec079f2e6396acb2a87`. The
[machine-readable qualification record](../validation/infiniband-20261104.json)
retains exact source, report, raw-artifact, image, binary and upstream revision
identities, separate outcomes, and the independent audit's scope.

| Check | AMD64 | ARM64 |
|---|---|---|
| Native module tests, race checks and vet | Passed | Passed |
| Host-safe harness | 104 passed | 104 passed |
| Expanded perftest | 52 pairs passed | 52 pairs passed |
| Pyverbs | 71 passed, 7 declared skips | 72 passed, 6 declared skips |
| Google rdma-unit-test | 63 passed | 63 passed |
| Queue stress | 14 pairs passed | 14 pairs passed |
| Driver unbind/rebind | Both endpoints recovered | Both endpoints recovered |
| Broader resource, isolation, lifecycle, fault and Ethernet checks | 253 passed | 253 passed |
| Standalone smoke | 36 passed | 36 passed |
| NICo IB discovery | Both guest calls passed | Not run |
| PCI function reset (FLR/AF-FLR) | Unqualified | Unqualified |

The unchanged Google local-HCA loopback test completed 40 rounds of 50,000
SENDs: two million sends on each architecture. Its durations were 258.095 seconds
on AMD64 and 320.391 seconds on ARM64. Perftest pairs exercise both placements
across the two guests. Queue stress verifies the requested 1,024-entry queues
and 16 read/atomic credits; perftest results establish completion rather than
whole-buffer integrity. Separate content-checking probes cover remote transfers
and recovery, including 18 paired transfers per unbind/rebind run. The capacity
probe advertised 128 QPs and repeatedly exhausted and recovered 124 usable
application slots after driver/test reservations.

The Pyverbs skips are explicit upstream conditions: five Ethernet raw-QP cases,
a negative case requiring an empty GID slot, and, on AMD64, one UD resource case
whose randomized flags selected unsupported multicast loopback blocking. The
runner accepts only the declared case and exact reason; additional or unexpected
skips fail the profile. The unchanged NICo discovery function matched actual
PCI, GUID and sysfs evidence on both AMD64 guests; two pristine classifier tests
also passed during image build. This does not qualify a full NICo controller
or Scout deployment, or the helper on ARM64.

All fixture cleanup passed. Final inventories and runtime identities matched
their baselines, including all 14 pre-existing ARM64 VMs and their NICo stack.
The basic runs used matching source, probe and image identities within each
architecture. The final audit reparsed raw outputs/XML, verified hashes and
exits, and kept the function-reset exclusion separate from passing checks.

The installed native frontend used for this record exposed bus reset without
explicit FLR/AF-FLR.
Both function-reset probes therefore remained unqualified and performed no
reset; they did not substitute a bus reset. Full InfiniBand qualification is
not claimed. Multicast/IPoIB, RDMA CM, application SRQs/XRC/DC, GPU/NCCL/RoCE,
larger fabrics and physical-hardware performance remain outside this profile.
Boot logs retain optional vendor-probe/MAD and IPoIB initialization warnings.
The expanded runs had no kernel crash/stack-trace or memory-key, transport-domain
or UAR allocation failures; deliberately invalid operations retain their
expected diagnostic errors.

### ARM64, 2026-10-30

On 2026-10-30, both stack manifests passed `vm stack validate` on an ARM64 Linux
host. Seventeen harness tests passed on macOS and Linux. The fixture's host
preflight confirmed the matching managed client/daemon and native KVM. The
ARM64 guest image built successfully. The installed client/daemon revision was
`6f782dc600f4777a46efe732d93037df6eca3d6a` (state schema 51); the device used the
library's pinned SDK dependency `e220a9ae17b443f68403ebcab3ebf473c27ce655`.

The ARM64 standalone run, `probe-08`, passed all 36 reported checks and cleanup:

- Stock HCA discovery, cold-start non-ACTIVE state, and OpenSM `SUBNET UP` with
  distinct LIDs 1 and 2.
- Twenty content-checked RC ping-pong runs, including polling and completion
  events in both directions and four runs after restart.
- Twenty-eight paired verbs scenarios: RDMA READ/WRITE and UD integrity,
  selected protection failures, and fresh positive transfers after restart.
  Revoked-key checks also verified successful access after re-registration.
- Increasing local PMA counters and valid counter queries to each peer's LID.
- Endpoint A observing link-down when B stopped, stable node/port GUIDs,
  OpenSM resweep and reactivation, and successful fresh transfers.
- Complete native/kernel/SM/serial log collection and removal of both fixture
  VMs and their stack. The original 14 host VMs remained unchanged.

The full Linux device-module tests, `go vet ./...`, and model/IB race checks
passed. All 451 device source files in the successful run match the local
implementation. The composed device/fixture source snapshot SHA-256 is
`e0babef30f45a6df3b049825476e530ad13653452c2cbde9c2a6f836cabc728a`;
the `probe-08/report.json` SHA-256 is
`4e1b566fff38d755fc985e12bd6d6b189e0b67fab6cbabaa7d1f6b5818663ae2`.
Firmware debug tracing was enabled for this run. Earlier failed probes and their
diagnostics are retained separately; a later success does not rewrite them.

OpenSM receives explicit unsupported-attribute replies for optional vendor MADs
such as `MLNXExtendedPortInfo`; standard discovery and subnet activation pass.
These results qualify the stated smoke cases on this ARM64 profile. They do not
complete all IB-01 through IB-08 gates or establish physical performance.

The ARM64 development image has identity
`sha256:b6b1675c45fce546a86caf378d56ddc319b453f77fcaf02492e3beec04c9622a`.
Its parent image identity is
`901da90e024596ebeffc8a39ffe486892689ac6bff6eb493b55547650200d973`.
The build verified the four required kernel modules with `modinfo` and recorded:

| Component | Version |
| --- | --- |
| Guest kernel | `7.0.0-38-generic` |
| Kernel modules | `7.0.0-38.38` |
| rdma-core, libmlx5 provider, verbs tools, IB diagnostics | `61.0-2ubuntu3` |
| OpenSM | `3.3.23-3.1build1` |
| perftest | `25.01.0+0.80-1build1` |
| GCC metapackage | `4:15.2.0-5ubuntu1` |

The probe compiled with `-std=c11 -Wall -Wextra -Werror`. Its source SHA-256 is
`db60d7c9255310637a7e2f161ef0da3ba35d336e74cdbb21c0a0868ac3968f9f` and its
ARM64 binary SHA-256 is
`1e96575b538aa1674d52b8af876d39798384c09860be1acd1e90056c4dbe1017`.
The image stores both hashes under `/usr/local/share/infiniband-fixture/`.

The build log is `infiniband-guest-build-5.log` in the isolated test workspace.
The provisioner installs the distribution's `linux-modules` package and verifies
the required modules before publishing the image.

### AMD64, 2026-10-30

The AMD64 parent and fixture images built successfully on an AMD EPYC 9R45
Linux/KVM host. The standalone run, `amd64/probe-01`, passed all 36 reported
checks and cleanup in 107.323 seconds without implementation changes. It
covered stock-driver discovery and OpenSM activation, 20 content-checked RC
ping-pong runs, 28 paired verbs scenarios, local and peer PMA queries, and
endpoint restart with stable GUIDs and fresh transfers. Native/kernel/SM/serial
logs were collected, and cleanup left no VMs or stacks on the fresh test host.
Guest version logs and runtime inventory independently confirmed x86_64 guests
using KVM and host CPU passthrough.
Firmware debug tracing retained its default `off` setting.

The installed client/daemon used revision
`47d0263bf2d2b822880b93ccb22437a743e7cfce` and state schema 51. `vm version`
reported `1.0.0-dev` with unknown revision and build time; the binary's Go build
information verified that exact revision with `vcs.modified=false`. Its SHA-256 is
`c0bc871f448c61db51c0758037449fb4fb735ca6fa07ac02fe5cf260c14f0b38`.
Runtime device-package builds used that runtime's embedded SDK. Separate full
module tests, model/IB race checks, and `go vet ./...` passed on AMD64 using the
library's pinned SDK `e220a9ae17b443f68403ebcab3ebf473c27ce655`; all 17
host-safe harness regressions also passed there.

All 451 device source files, 14 authored fixture files, and the staged probe
source matched the successful run's source snapshot. The SHA-256 of its
canonical file entries is
`c4cdd7d1b7b7177bfb386e058de154e1c503f9b7d7f05ef09560551210775b4f`;
the `amd64/probe-01/report.json` SHA-256 is
`6952952d8165673a5cdfa6f4ff0e036b022fc8fca93095d42bff5b4c80a2dabe`.

The AMD64 development image has identity
`sha256:b6d717c0f0a344f11386718fdb75698ec46abbd335fb7c70fc0963fb6b1e1793`.
Its parent image identity is
`sha256:2c2455b3017ae782c0b45e954e919652ee0f93a4c8860af8c1f907aeddff2bac`.
Both AMD64 guests recorded the same kernel, kernel-module package, and userspace
package versions listed in the ARM64 table above, with native AMD64 binaries.
The image build compiled the probe with `-std=c11 -Wall -Wextra -Werror` and
verified the required kernel modules. The probe source SHA-256 is
`db60d7c9255310637a7e2f161ef0da3ba35d336e74cdbb21c0a0868ac3968f9f`;
its AMD64 binary SHA-256 is
`a5473f52e18f2a9acc9a489ac2817d140ab998b6c7e02535b7b2a4c36d6e10b6`.
The retained evidence includes `amd64/guest-image-build.log`,
`amd64/runtime-build-info.log`, and `amd64/verification.json`.

These historical results qualify the stated smoke cases on this AMD64 profile.
The separate broader qualification below covers additional selected cases on a
later source snapshot. Neither architecture's smoke run establishes physical
performance.

### Broader AMD64 qualification, 2026-10-30

The full broader run, `extended-amd64/run-11`, passed all **253 reported checks**
and cleanup in **614.469 seconds** on native AMD64 KVM. All five groups ran:
resources, isolation, lifecycle, faults, and coexistence. Independent verification
passed, including unique check/log/checkpoint labels, retained diagnostic and
manifest hashes, source correspondence, applied native faults, Ethernet results,
KVM inventory, and absence of fixture VMs and stacks after cleanup.

The run qualified the following selected cases:

- Resource and boundary behavior in both directions: RNR and ACK retry exhaustion,
  peer-QP reset flushing, payload boundaries/concurrency, CQ overrun with
  `IBV_EVENT_CQ_ERR`, and QP capacity exhaustion and recovery. The capacity test
  allocated 60 additional QPs per pass and recovered that capacity after release.
- Independent fabrics with deliberately overlapping LIDs/QPNs. Guarded INIT-state
  QPs, accepted/rejected packet counters, management GUID queries, and fresh
  bidirectional transfers verified containment and subsequent usability.
- Abrupt peer loss while a SEND was admitted and pending. Both endpoints supplied
  matching RNR round-trip counter evidence, empty-CQ/RTS state, and process-liveness
  checks before `vm kill`. The client completed the pending WR with status 12;
  the survivor observed link-down. Restart preserved GUIDs, OpenSM reactivated
  the pair, and fresh transfers passed. This is separate from the standalone
  smoke's graceful stop/start test.
- Six bounded fault profiles with actual applied native records: drop recovery,
  duplicate delivery, malformed-packet recovery, response reordering, retry
  exhaustion, and UD loss. Reordering evidence contained distinct packet sequence
  numbers; configuration and expired holds were not counted as applied faults.
  Each profile also required the expected guest result and fresh-transfer recovery.
- Continuous traffic on separate native mlx5 Ethernet devices throughout the IB
  phases: **4,854 rounds**, **86,242,125 verified bytes in each direction**, and
  **19 advancing checkpoints**. Exact interface/MAC selection and
  `SO_BINDTODEVICE` kept the stream on the test devices; final byte counts and
  crossed SHA-256 digests matched.

Stock-driver guest testing exposed and verified three device corrections:
`QUERY_QP` now permits the kernel's UID-zero read-only query of a user-owned QP
while preserving ownership checks on mutations; CQ-overrun events use the
CQ-error CQN/syndrome layout expected by Linux; and actual QP capacity exhaustion
returns firmware exceeded-limit status `0x8`, mapped to `ENOMEM`, rather than
`BAD_PARAM`/`EINVAL`. Model regressions cover all three. Full AMD64 module tests,
model/IB/native-wrapper race checks, and `go vet ./...` passed in
`extended-amd64/linux-module-tests-05.log`. The normal host-safe fixture runner
passed **80 regressions**, including real SIGTERM cancellation during a blocked
subprocess, strict lifecycle evidence, and unique evidence labels.

The final standalone rerun, `extended-amd64/smoke-03`, also passed all **36 checks**
and cleanup, including 20 RC ping-pong runs and 28 paired verbs scenarios. Its
457 device files, three generated ROM files, probe source/binary, and guest image
match the broader run. Only the later changes to `extended.py` and its label
regression differ in its fixture snapshot; neither file executes in standalone
smoke. The older ARM64 and AMD64 smoke records above remain distinct evidence.

The final broader source snapshot matches 457 device files, 25 authored fixture
files, the staged probe source, and three generated ROM files. These hashes
identify the tested working sources; starting repository revisions alone do not
identify staged changes. Retained evidence is in `extended-amd64/verification.json`,
`smoke-verification.json`, and the original reports and command logs:

| Artifact | SHA-256 |
| --- | --- |
| `run-11/report.json` | `f06ea3e911f739e5fe61cdb33fcb675c3015b7fcd81f0d0e93a135fc611844d9` |
| Broader source snapshot | `c72d8507836ab3671e355bf5827f20f11c14bbb57ba6d3ae795b2e1d6a99b208` |
| `smoke-03/report.json` | `bcabdb204074b6bf44fde3c8e1c91a319503e09c098b3ab93b0afa907d6b163a` |
| Standalone source snapshot | `ac66b8d463dd4fdd2c148fb11f87fe28aed4287e56e884ffc04949c45c177b4c` |
| Probe source | `a1515fde80adc94f47de99cad08f983562fe5742d133895656417bd05ee4feae` |
| Probe AMD64 binary | `e9acfb79cd2acec8f546921a3a46efe607b53fa726747d2bbe6875a6b1dc29d5` |

The guest image identity is
`sha256:ab60900105c0c777e90cdfdb424b7752d686f1b538e1271f63a231b8a6f14fe6`,
with parent
`sha256:2c2455b3017ae782c0b45e954e919652ee0f93a4c8860af8c1f907aeddff2bac`.
The runtime client/daemon revision and binary hash, pinned module-test SDK,
guest kernel, and distribution package versions are the same as the AMD64
record above. The cached image contains the updated compiled probe; image and
probe identities were checked in every IB guest used by the broader run.

Earlier failed and partial reports remain archived with their original outcomes.
The final AMD64 run qualifies **selected IB-03 through IB-08 cases**, not every
contract gate. RShim coexistence, PCI function reset, driver unbind/rebind, and
physical-performance claims remain outside this evidence.

### Broader ARM64 qualification, 2026-10-30

The full broader run, `extended-arm64/run-01`, passed all **253 reported checks**
and cleanup in **845.099 seconds** on native ARM64 KVM. All five groups ran:
resources, isolation, lifecycle, faults, and coexistence, covering the same
selected cases described for AMD64 above. No implementation changes were needed.
The date is local Pacific time; the retained reports use 2026-10-31 UTC.

Independent evidence and raw-output audits passed. The latter checked 124 RC
endpoint outputs, 372 basic verbs endpoint results, and 57 advanced results
against their scenario-specific bytes, operation counts, completion statuses,
and guard semantics. Both isolation attempts produced three local receive
rejections with no foreign accepted or rejected traffic. QP capacity recovered
after allocating 60 additional QPs; overflowing a three-entry CQ produced
`IBV_EVENT_CQ_ERR`. Pending-SEND readiness included reciprocal RNR counter growth
before peer loss, followed by WC status 12, link-down, stable GUIDs, a fresh
OpenSM sweep, and successful new transfers after restart.

All six fault profiles produced applied native records: one each for drop
recovery, duplication, malformed-packet recovery, reordering, and UD loss, plus
three drops for retry exhaustion. Native mlx5 Ethernet completed **6,549 rounds**
and **116,385,853 verified bytes in each direction**, with matching crossed
digests and **19 advancing checkpoints**. Cleanup removed every fixture VM and
stack. The 14 pre-existing VMs retained their configuration and runtime
identities, and their stack inventory was unchanged; growing allocated disk
bytes were excluded from the preservation comparison.

The subsequent standalone run, `extended-arm64/smoke-01`, passed all **36 checks**
and cleanup in **131.788 seconds**, including 20 RC ping-pong runs and 28 paired
verbs scenarios. Both runs used the exact same source snapshot, guest image,
and compiled probe. The snapshot matches 457 device files, 25 authored fixture
files, the staged probe source, and three generated ROM files. The tested
library revision was `df96c520a0643afa72521e2ceb986dae42287a36` and examples revision
was `d461579af5030013907c08b98a1617819847c57a`.

Full ARM64 module tests, model/IB/native-wrapper race checks, and `go vet ./...`
passed in `extended-arm64/module-tests.log`; all **80 host-safe regressions**
passed in `extended-arm64/qualification.log`. Module checks used the pinned SDK
`e220a9ae17b443f68403ebcab3ebf473c27ce655`. The source workspace used the examples'
core pin `d2253fd61664bbf098d29d615ab8f985ba00bee5`; live operations used the
existing matching installed client and daemon, revision
`6f782dc600f4777a46efe732d93037df6eca3d6a`, state schema 51, with binary SHA-256
`35b5a169f3f64d49fbea1cf29596161d8b7685efc52d24293aaa91f8f6e75987`.
Runtime device builds used that installed runtime's embedded SDK.

The guest retained kernel `7.0.0-38-generic` and the distribution package
versions listed in the original ARM64 table above. Its updated image identity is
`sha256:a657cd71aefec3dd928e624f7a8a45ba391c57cf76db1aff8780916389bbf346`,
with parent
`sha256:901da90e024596ebeffc8a39ffe486892689ac6bff6eb493b55547650200d973`.
Retained evidence is in `extended-arm64/verification.json`,
`raw-verification.json`, `smoke-verification.json`, and the original reports
and command logs:

| Artifact | SHA-256 |
| --- | --- |
| `run-01/report.json` | `9dce2a44834df0f91da7d17895e502a326f864e25d1e38bbf7af138209b8a9d5` |
| `smoke-01/report.json` | `d7096ed062f55029890467babc48d0763a28da09215d4f5c4bd7f8db6e239eb6` |
| Shared broader/standalone source snapshot | `a0234484dba76fb2befb4de7b0ba246dc5ecc3b873283976c4fe112c1764e67a` |
| Probe source | `a1515fde80adc94f47de99cad08f983562fe5742d133895656417bd05ee4feae` |
| Probe ARM64 binary | `e478d410cb2c08db25bef46bfb0f5f5b41db19c9c6fe49ed9d3375c38edc22e8` |

As on AMD64, this qualifies selected IB-03 through IB-08 cases. RShim coexistence,
PCI function reset, driver unbind/rebind, and physical performance remain
outside the evidence.
